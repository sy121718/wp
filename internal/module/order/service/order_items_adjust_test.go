package orderservice

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryenums "go_wp/internal/module/inventory/enums"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

// memOrderTxState 模拟可回滚的单事务订单状态，供服务层改单/换品/补发单测验证原子提交与回滚。
type memOrderTxState struct {
	order         ordermodel.OrderEntity
	items         []*ordermodel.OrderItemEntity
	nextItemID    uint64
	shipped       map[uint64]int
	allocated     map[uint64]int
	pendingPlans  int
	hasPacked     bool
	stockAvail    map[string]int // SKU -> available stock
	releasedCalls []inventorycontract.ReserveStockLine
	reservedCalls []inventorycontract.ReserveStockLine
	replacements  []*ordermodel.ItemReplacementEntity
	logs          []*ordermodel.OrderStatusLogEntity
}

func (m *memOrderTxState) clone() *memOrderTxState {
	cp := &memOrderTxState{
		order:        m.order,
		nextItemID:   m.nextItemID,
		shipped:      make(map[uint64]int, len(m.shipped)),
		allocated:    make(map[uint64]int, len(m.allocated)),
		pendingPlans: m.pendingPlans,
		hasPacked:    m.hasPacked,
		stockAvail:   make(map[string]int, len(m.stockAvail)),
	}
	for k, v := range m.shipped {
		cp.shipped[k] = v
	}
	for k, v := range m.allocated {
		cp.allocated[k] = v
	}
	for k, v := range m.stockAvail {
		cp.stockAvail[k] = v
	}
	for _, it := range m.items {
		itCopy := *it
		cp.items = append(cp.items, &itCopy)
	}
	cp.releasedCalls = append([]inventorycontract.ReserveStockLine(nil), m.releasedCalls...)
	cp.reservedCalls = append([]inventorycontract.ReserveStockLine(nil), m.reservedCalls...)
	cp.replacements = append([]*ordermodel.ItemReplacementEntity(nil), m.replacements...)
	cp.logs = append([]*ordermodel.OrderStatusLogEntity(nil), m.logs...)
	return cp
}

func (m *memOrderTxState) applyPatch(fields map[string]any) {
	if v, ok := fields["membership_discount_total"].(int64); ok {
		m.order.MembershipDiscountTotal = v
	}
	if v, ok := fields["discount_details"].(json.RawMessage); ok {
		m.order.DiscountDetails = v
	}
	if v, ok := fields["subtotal"].(int64); ok {
		m.order.Subtotal = v
	}
	if v, ok := fields["discount_total"].(int64); ok {
		m.order.DiscountTotal = v
	}
	if v, ok := fields["discount_amount"].(int64); ok {
		m.order.DiscountAmount = v
	}
	if v, ok := fields["total"].(int64); ok {
		m.order.Total = v
	}
	if v, ok := fields["base_total"].(int64); ok {
		m.order.BaseTotal = v
	}
	if v, ok := fields["status"].(string); ok {
		m.order.Status = v
	}
}

func (m *memOrderTxState) applyItemPatch(id uint64, fields map[string]any) {
	for _, it := range m.items {
		if it.ID != id {
			continue
		}
		if v, ok := fields["quantity"].(int); ok {
			it.Quantity = v
		}
		if v, ok := fields["unit_price"].(int64); ok {
			it.UnitPrice = v
		}
		if v, ok := fields["line_subtotal"].(int64); ok {
			it.LineSubtotal = v
		}
		if v, ok := fields["coupon_discount"].(int64); ok {
			it.CouponDiscount = v
		}
		if v, ok := fields["membership_discount"].(int64); ok {
			it.MembershipDiscount = v
		}
		if v, ok := fields["rule_discount"].(int64); ok {
			it.RuleDiscount = v
		}
		for key, target := range map[string]*json.RawMessage{"coupon_snapshot": &it.CouponSnapshot, "discount_snapshot": &it.DiscountSnapshot, "purchase_snapshot": &it.PurchaseSnapshot} {
			if v, ok := fields[key].(json.RawMessage); ok {
				*target = v
			}
		}
		if v, ok := fields["line_discount"].(int64); ok {
			it.LineDiscount = v
		}
		if v, ok := fields["line_total"].(int64); ok {
			it.LineTotal = v
		}
		if v, ok := fields["sku"].(string); ok {
			it.SKU = v
		}
		if v, ok := fields["variant_id"].(string); ok {
			it.VariantID = v
		}
		if v, ok := fields["product_id"].(string); ok {
			it.ProductID = v
		}
		if v, ok := fields["product_name"].(string); ok {
			it.ProductName = v
		}
		if v, ok := fields["variant_label"].(string); ok {
			it.VariantLabel = v
		}
		if v, ok := fields["is_bundle"].(bool); ok {
			it.IsBundle = v
		}
		if v, ok := fields["sku_lines"]; ok {
			switch raw := v.(type) {
			case json.RawMessage:
				it.SKULines = raw
			case []byte:
				it.SKULines = raw
			}
		}
	}
}

func newMemAdjustOps(state *memOrderTxState) adjustItemsTxOps {
	var txState *memOrderTxState
	return adjustItemsTxOps{
		runTx: func(_ context.Context, fn func(tx *gorm.DB) error) error {
			txState = state.clone()
			if err := fn(nil); err != nil {
				txState = nil
				return err
			}
			*state = *txState
			txState = nil
			return nil
		},
		lockOrder: func(_ context.Context, _ *gorm.DB, _ string, orderID uint64) (*ordermodel.OrderEntity, error) {
			if txState.order.ID != orderID {
				return nil, nil
			}
			cp := txState.order
			return &cp, nil
		},
		listItems: func(_ context.Context, _ *gorm.DB, _ uint64) ([]*ordermodel.OrderItemEntity, error) {
			return txState.items, nil
		},
		shipmentProgress: func(_ context.Context, _ *gorm.DB, _ string, _ uint64) (shipmentProgress, error) {
			return shipmentProgress{shipped: txState.shipped, allocated: txState.allocated}, nil
		},
		cancelPendingPackages: func(_ context.Context, _ *gorm.DB, _ *ordermodel.OrderEntity) (int, bool, error) {
			n := txState.pendingPlans
			txState.pendingPlans = 0
			return n, txState.hasPacked, nil
		},
		releaseStock: func(_ context.Context, _ *gorm.DB, req *inventorycontract.ReserveStockReq) error {
			for _, l := range req.Lines {
				txState.stockAvail[l.SKUCode] += l.Quantity
				txState.releasedCalls = append(txState.releasedCalls, l)
			}
			return nil
		},
		reserveStock: func(_ context.Context, _ *gorm.DB, req *inventorycontract.ReserveStockReq) error {
			for _, l := range req.Lines {
				if txState.stockAvail[l.SKUCode] < l.Quantity {
					return inventoryenums.Err(inventoryenums.ErrStockInsufficient)
				}
			}
			for _, l := range req.Lines {
				txState.stockAvail[l.SKUCode] -= l.Quantity
				txState.reservedCalls = append(txState.reservedCalls, l)
			}
			return nil
		},
		deleteItems: func(_ context.Context, _ *gorm.DB, _ uint64, ids []uint64) error {
			del := map[uint64]bool{}
			for _, id := range ids {
				del[id] = true
			}
			kept := txState.items[:0]
			for _, it := range txState.items {
				if !del[it.ID] {
					kept = append(kept, it)
				}
			}
			txState.items = kept
			return nil
		},
		updateItemFields: func(_ context.Context, _ *gorm.DB, id uint64, fields map[string]any) error {
			txState.applyItemPatch(id, fields)
			return nil
		},
		createItems: func(_ context.Context, _ *gorm.DB, items []*ordermodel.OrderItemEntity) error {
			for _, it := range items {
				txState.nextItemID++
				it.ID = txState.nextItemID
				cp := *it
				txState.items = append(txState.items, &cp)
			}
			return nil
		},
		patchOrder: func(_ context.Context, _ *gorm.DB, _ string, _ uint64, fields map[string]any) error {
			txState.applyPatch(fields)
			return nil
		},
		createLog: func(_ context.Context, _ *gorm.DB, log *ordermodel.OrderStatusLogEntity) error {
			cp := *log
			txState.logs = append(txState.logs, &cp)
			return nil
		},
	}
}

func TestAdjustOrderItemsModifyDeleteAddAndRollback(t *testing.T) {
	snaps := map[string]*productcontract.VariantSnapshot{
		"v-new": {
			VariantID: "v-new", ProductID: "p-new", ProjectID: "proj-1",
			ProductName: "新品背包", VariantLabel: "黑色", SKU: "BAG-BLK", Price: 8000, Enabled: true,
		},
	}
	svc := &Service{product: &stubOrderImportProduct{snaps: snaps}}

	t.Run("待发货改量删行加新品并净调预占、作废待发包、重算总额且不动地址与运费", func(t *testing.T) {
		state := &memOrderTxState{
			order: ordermodel.OrderEntity{
				ID: 10, ProjectID: "proj-1", OrderNo: "ORD-10", Status: orderStatusReadyToShip,
				Currency: "CNY", Subtotal: 13000, DiscountTotal: 1000, MembershipDiscountTotal: 300, DiscountAmount: 1400,
				ShippingTotal: 1500, CustomerShippingFee: 1500, TaxTotal: 0, Total: 13100, BaseTotal: 13100,
				ShipName: "张三", ShipAddress: "原收货地址 100 号",
			},
			items: []*ordermodel.OrderItemEntity{
				{ID: 1, OrderID: 10, ProductID: "p-1", VariantID: "v-1", ProductName: "T恤", SKU: "SKU-A", UnitPrice: 3000, Quantity: 3, LineSubtotal: 9000, CouponDiscount: 900, MembershipDiscount: 300, RuleDiscount: 100, LineDiscount: 1300, LineTotal: 7700, CouponSnapshot: json.RawMessage(`{"couponId":1}`), DiscountSnapshot: json.RawMessage(`{"quantity":3,"unitPrice":3000,"couponDiscount":900,"membershipDiscount":300,"rules":[{"ruleId":"rule","ruleName":"活动","kind":"fixed","amount":100}]}`), SKULines: ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "SKU-A", Qty: 1}})},
				{ID: 2, OrderID: 10, ProductID: "p-2", VariantID: "v-2", ProductName: "袜子", SKU: "SKU-B", UnitPrice: 2000, Quantity: 2, LineSubtotal: 4000, CouponDiscount: 100, LineDiscount: 100, LineTotal: 3900, CouponSnapshot: json.RawMessage(`{"couponId":1}`), DiscountSnapshot: json.RawMessage(`{"quantity":2,"unitPrice":2000,"couponDiscount":100}`), SKULines: ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "SKU-B", Qty: 1}})},
			},
			nextItemID:   2,
			shipped:      map[uint64]int{},
			allocated:    map[uint64]int{1: 3, 2: 2},
			pendingPlans: 1,
			stockAvail:   map[string]int{"SKU-A": 10, "SKU-B": 10, "BAG-BLK": 5},
		}

		// SKU-A: 3 -> 1（净释放 2），删除 SKU-B（净释放 2），新增 BAG-BLK × 2 单价 75.00（净预占 2）。
		err := svc.adjustOrderItemsWithOps(context.Background(), "proj-1", &orderdto.AdjustOrderItemsReq{
			ProjectID: "proj-1", OrderID: 10, Reason: "客户要求换购", OperatorID: 9, OperatorName: "ops",
			Items: []orderdto.AdjustOrderItemLine{
				{OrderItemID: 1, Quantity: 1},
				{OrderItemID: 0, VariantID: "v-new", Quantity: 2, UnitPrice: "75.00"},
			},
		}, newMemAdjustOps(state))
		if err != nil {
			t.Fatalf("改单失败: %v", err)
		}
		// 订单行：保留 1（qty=1, 3000）+ 新增 3（qty=2, 15000）=> 小计 18000 - 原行冻结优惠 433 + 运费 1500 = 19067。
		if len(state.items) != 2 {
			t.Fatalf("剩余行数 = %d，期望 2", len(state.items))
		}
		if state.order.Subtotal != 18000 || state.order.Total != 19067 || state.order.BaseTotal != 19067 {
			t.Fatalf("金额重算异常: sub=%d total=%d base=%d", state.order.Subtotal, state.order.Total, state.order.BaseTotal)
		}
		if state.order.DiscountTotal != 300 || state.order.MembershipDiscountTotal != 100 || state.order.DiscountAmount != 433 {
			t.Fatalf("冻结优惠分项错误: %+v", state.order)
		}
		if state.order.ShippingTotal != 1500 || state.order.CustomerShippingFee != 1500 || state.order.ShipAddress != "原收货地址 100 号" {
			t.Fatalf("不应改动收货地址与运费: %+v", state.order)
		}
		if state.pendingPlans != 0 || state.order.Status != ordermodel.OrderStatusPaid {
			t.Fatalf("未发待包应作废并回退 paid: plans=%d status=%s", state.pendingPlans, state.order.Status)
		}
		if state.stockAvail["SKU-A"] != 12 || state.stockAvail["SKU-B"] != 12 || state.stockAvail["BAG-BLK"] != 3 {
			t.Fatalf("净预占库存差额不对: %+v", state.stockAvail)
		}
		if len(state.logs) != 1 {
			t.Fatalf("应写 1 条状态操作日志，实际 %d", len(state.logs))
		}
	})

	t.Run("部分发货严禁删除已出库行或修改已出库行数量", func(t *testing.T) {
		state := &memOrderTxState{
			order: ordermodel.OrderEntity{ID: 11, ProjectID: "proj-1", OrderNo: "ORD-11", Status: orderStatusPartialShipped, Subtotal: 10000, Total: 10000},
			items: []*ordermodel.OrderItemEntity{
				{ID: 1, OrderID: 11, ProductID: "p-1", VariantID: "v-1", SKU: "SKU-A", UnitPrice: 5000, Quantity: 1, LineSubtotal: 5000, LineTotal: 5000},
				{ID: 2, OrderID: 11, ProductID: "p-2", VariantID: "v-2", SKU: "SKU-B", UnitPrice: 5000, Quantity: 1, LineSubtotal: 5000, LineTotal: 5000},
			},
			nextItemID: 2,
			shipped:    map[uint64]int{1: 1}, // 第 1 行已发
			allocated:  map[uint64]int{1: 1},
			hasPacked:  true,
			stockAvail: map[string]int{"SKU-A": 5, "SKU-B": 5, "BAG-BLK": 5},
		}

		// 尝试删除已出库行 1 -> 拒绝。
		err := svc.adjustOrderItemsWithOps(context.Background(), "proj-1", &orderdto.AdjustOrderItemsReq{
			ProjectID: "proj-1", OrderID: 11,
			Items: []orderdto.AdjustOrderItemLine{{OrderItemID: 2, Quantity: 2}},
		}, newMemAdjustOps(state))
		if facing.KeyOf(err) != orderenums.ErrStatusTransition {
			t.Fatalf("删除已出库行应报 %s，实际 %v", orderenums.ErrStatusTransition, err)
		}

		// 尝试修改已出库行 1 数量 1 -> 2 -> 拒绝。
		err = svc.adjustOrderItemsWithOps(context.Background(), "proj-1", &orderdto.AdjustOrderItemsReq{
			ProjectID: "proj-1", OrderID: 11,
			Items: []orderdto.AdjustOrderItemLine{
				{OrderItemID: 1, Quantity: 2},
				{OrderItemID: 2, Quantity: 1},
			},
		}, newMemAdjustOps(state))
		if facing.KeyOf(err) != orderenums.ErrStatusTransition {
			t.Fatalf("修改已出库行数量应报 %s，实际 %v", orderenums.ErrStatusTransition, err)
		}

		// 保持已出库行 1 不变，只修改未出库行 2 数量并追加新品 -> 成功！
		err = svc.adjustOrderItemsWithOps(context.Background(), "proj-1", &orderdto.AdjustOrderItemsReq{
			ProjectID: "proj-1", OrderID: 11,
			Items: []orderdto.AdjustOrderItemLine{
				{OrderItemID: 1, Quantity: 1},
				{OrderItemID: 2, Quantity: 2},
				{OrderItemID: 0, VariantID: "v-new", Quantity: 1},
			},
		}, newMemAdjustOps(state))
		if err != nil {
			t.Fatalf("部分发货改未出库行失败: %v", err)
		}
		if len(state.items) != 3 || state.order.Subtotal != 5000+10000+8000 || state.order.Status != orderStatusPartialShipped {
			t.Fatalf("部分发货改单结果异常: items=%d sub=%d status=%s", len(state.items), state.order.Subtotal, state.order.Status)
		}
	})

	t.Run("库存不足时整事务回滚", func(t *testing.T) {
		state := &memOrderTxState{
			order: ordermodel.OrderEntity{ID: 12, ProjectID: "proj-1", OrderNo: "ORD-12", Status: orderStatusReadyToShip, Subtotal: 3000, Total: 3000},
			items: []*ordermodel.OrderItemEntity{
				{ID: 1, OrderID: 12, ProductID: "p-1", VariantID: "v-1", SKU: "SKU-A", UnitPrice: 3000, Quantity: 1, LineSubtotal: 3000, LineTotal: 3000},
			},
			nextItemID:   1,
			shipped:      map[uint64]int{},
			allocated:    map[uint64]int{1: 1},
			pendingPlans: 1,
			stockAvail:   map[string]int{"SKU-A": 5, "BAG-BLK": 1}, // 仅 1 件可售，尝试买 3 件触发不足
		}
		err := svc.adjustOrderItemsWithOps(context.Background(), "proj-1", &orderdto.AdjustOrderItemsReq{
			ProjectID: "proj-1", OrderID: 12,
			Items: []orderdto.AdjustOrderItemLine{
				{OrderItemID: 1, Quantity: 1},
				{OrderItemID: 0, VariantID: "v-new", Quantity: 3},
			},
		}, newMemAdjustOps(state))
		if facing.KeyOf(err) != orderenums.ErrStockInsufficient {
			t.Fatalf("期望库存不足 %s，实际 %v", orderenums.ErrStockInsufficient, err)
		}
		if state.pendingPlans != 1 || len(state.items) != 1 || state.order.Total != 3000 || state.stockAvail["BAG-BLK"] != 1 {
			t.Fatalf("事务未回滚: plans=%d items=%d total=%d stock=%+v", state.pendingPlans, len(state.items), state.order.Total, state.stockAvail)
		}
	})

	t.Run("已冻结或非允许状态拒绝改单", func(t *testing.T) {
		now := time.Now()
		state := &memOrderTxState{
			order: ordermodel.OrderEntity{ID: 13, ProjectID: "proj-1", Status: ordermodel.OrderStatusPaid, FrozenAt: &now},
			items: []*ordermodel.OrderItemEntity{{ID: 1, OrderID: 13, Quantity: 1}},
		}
		err := svc.adjustOrderItemsWithOps(context.Background(), "proj-1", &orderdto.AdjustOrderItemsReq{
			ProjectID: "proj-1", OrderID: 13, Items: []orderdto.AdjustOrderItemLine{{OrderItemID: 1, Quantity: 2}},
		}, newMemAdjustOps(state))
		if !errors.Is(err, err) || facing.KeyOf(err) != orderenums.ErrOrderFrozen {
			t.Fatalf("冻结单应报 %s，实际 %v", orderenums.ErrOrderFrozen, err)
		}
	})
}
