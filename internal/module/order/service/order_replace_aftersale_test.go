package orderservice

import (
	"context"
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
)

func newMemReplaceOps(state *memOrderTxState) replaceOrderItemTxOps {
	var txState *memOrderTxState
	return replaceOrderItemTxOps{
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
		insertReplacement: func(_ context.Context, _ *gorm.DB, e *ordermodel.ItemReplacementEntity) error {
			cp := *e
			txState.replacements = append(txState.replacements, &cp)
			return nil
		},
		updateItemFields: func(_ context.Context, _ *gorm.DB, id uint64, fields map[string]any) error {
			txState.applyItemPatch(id, fields)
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

func TestReplaceOrderItemBundleComponentsAndRollback(t *testing.T) {
	snaps := map[string]*productcontract.VariantSnapshot{
		"v-bundle-new": {
			VariantID: "v-bundle-new", ProductID: "p-bundle-new", ProjectID: "proj-1",
			ProductName: "升级礼盒", VariantLabel: "尊享版", SKU: "BOX-PRO", Price: 29900, Enabled: true, IsBundle: true,
			SKULines: []productcontract.SKUVariantLine{{SKUCode: "COMP-1", Qty: 1}, {SKUCode: "COMP-2", Qty: 1}},
		},
	}
	svc := &Service{product: &stubOrderImportProduct{snaps: snaps}, inventory: manualCompositionInventory{}}

	t.Run("套餐换货自定义组件增删与每套件数、自动作废待发包并保留原购记录与审计", func(t *testing.T) {
		state := &memOrderTxState{
			order: ordermodel.OrderEntity{ID: 20, ProjectID: "proj-1", OrderNo: "ORD-20", Status: orderStatusReadyToShip},
			items: []*ordermodel.OrderItemEntity{
				{
					ID: 1, OrderID: 20, ProductID: "p-old", VariantID: "v-old", ProductName: "旧礼盒", SKU: "BOX-OLD",
					Quantity: 2, IsBundle: true,
					SKULines: ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "OLD-A", Qty: 1}, {SKUCode: "OLD-B", Qty: 2}}),
				},
			},
			shipped:      map[uint64]int{},
			allocated:    map[uint64]int{1: 2},
			pendingPlans: 1,
			stockAvail:   map[string]int{"OLD-A": 5, "OLD-B": 5, "COMP-1": 10, "COMP-3": 10},
		}

		// 换成 v-bundle-new 并自定义组件：删 COMP-2，改 COMP-1 × 3，新增 COMP-3 × 2（订单行 2 套 => 预占 COMP-1: 6, COMP-3: 4）。
		err := svc.replaceOrderItemWithOps(context.Background(), "proj-1", &orderdto.ReplaceItemForm{AllowCustomComposition: true,
			ProjectID: "proj-1", OrderID: 20, OrderItemID: 1,
			NewProductID: "p-bundle-new", NewVariantID: "v-bundle-new", NewSKUCode: "BOX-PRO",
			Quantity: 2, Reason: "客户升级套餐并更换组件", VoucherIDs: []string{"101", "102"},
			SkuLines: []orderdto.PackageSkuLine{{SKUCode: "COMP-1", Qty: 3}, {SKUCode: "COMP-3", Qty: 2}},
		}, 7, "admin", newMemReplaceOps(state))
		if err != nil {
			t.Fatalf("套餐换货失败: %v", err)
		}
		// 旧组件释放：OLD-A +2 -> 7, OLD-B +4 -> 9；新组件预占：COMP-1 -6 -> 4, COMP-3 -4 -> 6。
		if state.stockAvail["OLD-A"] != 7 || state.stockAvail["OLD-B"] != 9 || state.stockAvail["COMP-1"] != 4 || state.stockAvail["COMP-3"] != 6 {
			t.Fatalf("套餐换货库存变动异常: %+v", state.stockAvail)
		}
		if state.pendingPlans != 0 || state.order.Status != ordermodel.OrderStatusPaid {
			t.Fatalf("未发待包应作废并回退 paid: plans=%d status=%s", state.pendingPlans, state.order.Status)
		}
		if len(state.replacements) != 1 || state.replacements[0].OldSKUCode != "BOX-OLD" || state.replacements[0].NewSKUCode != "BOX-PRO" {
			t.Fatalf("原购换品记录缺失: %+v", state.replacements)
		}
		gotLines := ordermodel.DecodeSKULines(state.items[0].SKULines)
		if len(gotLines) != 2 || gotLines[0].SKUCode != "COMP-1" || gotLines[0].Qty != 3 || gotLines[1].SKUCode != "COMP-3" || gotLines[1].Qty != 2 {
			t.Fatalf("订单行组件快照未同步: %+v", gotLines)
		}
		if len(state.logs) != 1 {
			t.Fatalf("应写入状态审计日志，实际 %d", len(state.logs))
		}
	})

	t.Run("套餐换货新组件库存不足时整事务回滚", func(t *testing.T) {
		state := &memOrderTxState{
			order: ordermodel.OrderEntity{ID: 21, ProjectID: "proj-1", OrderNo: "ORD-21", Status: orderStatusReadyToShip},
			items: []*ordermodel.OrderItemEntity{
				{
					ID: 1, OrderID: 21, ProductID: "p-old", VariantID: "v-old", SKU: "BOX-OLD", Quantity: 2, IsBundle: true,
					SKULines: ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "OLD-A", Qty: 1}}),
				},
			},
			shipped:      map[uint64]int{},
			pendingPlans: 1,
			stockAvail:   map[string]int{"OLD-A": 5, "COMP-1": 2}, // 需要 2*3=6，库存仅 2
		}

		err := svc.replaceOrderItemWithOps(context.Background(), "proj-1", &orderdto.ReplaceItemForm{AllowCustomComposition: true,
			ProjectID: "proj-1", OrderID: 21, OrderItemID: 1,
			NewProductID: "p-bundle-new", NewVariantID: "v-bundle-new", NewSKUCode: "BOX-PRO",
			Quantity: 2, Reason: "缺货回滚测试", VoucherIDs: []string{"101"},
			SkuLines: []orderdto.PackageSkuLine{{SKUCode: "COMP-1", Qty: 3}},
		}, 7, "admin", newMemReplaceOps(state))
		if facing.KeyOf(err) != orderenums.ErrStockInsufficient {
			t.Fatalf("期望库存不足 %s，实际 %v", orderenums.ErrStockInsufficient, err)
		}
		if state.pendingPlans != 1 || state.items[0].SKU != "BOX-OLD" || state.stockAvail["OLD-A"] != 5 || len(state.replacements) != 0 {
			t.Fatalf("换品失败事务未回滚: plans=%d sku=%s stock=%+v reps=%d", state.pendingPlans, state.items[0].SKU, state.stockAvail, len(state.replacements))
		}
	})
}

type memAftersaleState struct {
	order        ordermodel.OrderEntity
	items        []*ordermodel.OrderItemEntity
	nextItemID   uint64
	returns      []*ordermodel.ReturnEntity
	outbounds    []*inventorycontract.OutboundDraft
	nextReturnID uint64
}

func newMemAftersaleOps(state *memAftersaleState) aftersaleTxOps {
	return aftersaleTxOps{
		runTx: func(_ context.Context, fn func(tx *gorm.DB) error) error {
			return fn(nil)
		},
		lockOrder: func(_ context.Context, _ *gorm.DB, _ string, orderID uint64) (*ordermodel.OrderEntity, error) {
			if state.order.ID != orderID {
				return nil, nil
			}
			cp := state.order
			return &cp, nil
		},
		listItems: func(_ context.Context, _ *gorm.DB, _ uint64) ([]*ordermodel.OrderItemEntity, error) {
			return state.items, nil
		},
		createItems: func(_ context.Context, _ *gorm.DB, items []*ordermodel.OrderItemEntity) error {
			for _, it := range items {
				state.nextItemID++
				it.ID = state.nextItemID
				cp := *it
				state.items = append(state.items, &cp)
			}
			return nil
		},
		patchOrder: func(_ context.Context, _ *gorm.DB, _ string, _ uint64, fields map[string]any) error {
			if v, ok := fields["subtotal"].(int64); ok {
				state.order.Subtotal = v
			}
			if v, ok := fields["total"].(int64); ok {
				state.order.Total = v
			}
			if v, ok := fields["base_total"].(int64); ok {
				state.order.BaseTotal = v
			}
			return nil
		},
		createReturn: func(_ context.Context, _ *gorm.DB, rt *ordermodel.ReturnEntity) error {
			state.nextReturnID++
			rt.ID = state.nextReturnID
			cp := *rt
			state.returns = append(state.returns, &cp)
			return nil
		},
		createReturnItems: func(_ context.Context, _ *gorm.DB, _ []*ordermodel.ReturnItemEntity) error {
			return nil
		},
		createReturnInbound: func(_ context.Context, _ *gorm.DB, _ *inventorycontract.ReturnInboundDraft) (string, error) {
			return "in-1", nil
		},
		createOutbound: func(_ context.Context, _ *gorm.DB, draft *inventorycontract.OutboundDraft) (string, error) {
			cp := *draft
			state.outbounds = append(state.outbounds, &cp)
			return "out-1", nil
		},
	}
}

func TestCreateAftersaleReshipDefaultZeroAndPricedReplacement(t *testing.T) {
	snaps := map[string]*productcontract.VariantSnapshot{
		"v-rep": {
			VariantID: "v-rep", ProductID: "p-rep", ProjectID: "proj-1",
			ProductName: "补发替代套餐", VariantLabel: "标准", SKU: "REP-KIT", Price: 9900, Enabled: true, IsBundle: true,
			SKULines: []productcontract.SKUVariantLine{{SKUCode: "R-A", Qty: 1}, {SKUCode: "R-B", Qty: 2}},
		},
	}
	svc := &Service{product: &stubOrderImportProduct{snaps: snaps}, inventory: manualCompositionInventory{}}

	t.Run("原行补发默认 0 元不增订单总额，写入 is_reship=true 补发行并下发 AS- 出库单", func(t *testing.T) {
		state := &memAftersaleState{
			order: ordermodel.OrderEntity{
				ID: 30, ProjectID: "proj-1", OrderNo: "ORD-30", Status: ordermodel.OrderStatusShipped,
				Currency: "CNY", Subtotal: 10000, Total: 11000, BaseTotal: 11000,
			},
			items: []*ordermodel.OrderItemEntity{
				{ID: 1, OrderID: 30, ProductID: "p-1", VariantID: "v-1", ProductName: "主商品", SKU: "MAIN-1", UnitPrice: 5000, Quantity: 2, LineSubtotal: 10000, LineTotal: 10000, SKULines: ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "MAIN-1", Qty: 1}})},
			},
			nextItemID: 1,
		}

		id, err := svc.createAftersaleWithOps(context.Background(), &orderdto.AftersaleCreateForm{
			ProjectID: "proj-1", OrderID: 30, ServiceType: afterReship, Reason: "运输破损补发",
			AttachmentIDs: []int64{11}, ReshipItemIDs: []uint64{1}, ReshipQuantities: []int{1},
			OperatorID: 5, OperatorName: "cs",
		}, newMemAftersaleOps(state))
		if err != nil || id == 0 {
			t.Fatalf("原行补发失败: id=%d err=%v", id, err)
		}
		if state.order.Subtotal != 10000 || state.order.Total != 11000 || state.order.BaseTotal != 11000 {
			t.Fatalf("默认 0 元补发不应增加订单金额: sub=%d total=%d base=%d", state.order.Subtotal, state.order.Total, state.order.BaseTotal)
		}
		if len(state.items) != 2 {
			t.Fatalf("应写入 1 条补发行，实际总行数 %d", len(state.items))
		}
		reshipRow := state.items[1]
		if !reshipRow.IsReship || reshipRow.ReshipSourceItemID == nil || *reshipRow.ReshipSourceItemID != 1 || reshipRow.UnitPrice != 0 || reshipRow.LineTotal != 0 || reshipRow.Quantity != 1 {
			t.Fatalf("补发行字段异常: %+v", reshipRow)
		}
		if len(state.outbounds) != 1 || len(state.outbounds[0].Lines) != 1 || state.outbounds[0].Lines[0].SKUCode != "MAIN-1" {
			t.Fatalf("AS- 出库单异常: %+v", state.outbounds)
		}
	})

	t.Run("补发换品+自定义套餐组件+带补发单价按 unitPrice*qty 计入订单总额", func(t *testing.T) {
		state := &memAftersaleState{
			order: ordermodel.OrderEntity{
				ID: 31, ProjectID: "proj-1", OrderNo: "ORD-31", Status: ordermodel.OrderStatusShipped,
				Currency: "CNY", Subtotal: 10000, Total: 11000, BaseTotal: 11000,
			},
			items: []*ordermodel.OrderItemEntity{
				{ID: 1, OrderID: 31, ProductID: "p-1", VariantID: "v-1", ProductName: "旧品", SKU: "OLD-1", UnitPrice: 10000, Quantity: 1, LineSubtotal: 10000, LineTotal: 10000},
			},
			nextItemID: 1,
		}

		_, err := svc.createAftersaleWithOps(context.Background(), &orderdto.AftersaleCreateForm{
			ProjectID: "proj-1", OrderID: 31, ServiceType: afterReship, Reason: "补发升级替代款并补差价",
			AttachmentIDs:      []int64{22},
			ReshipSourceItemID: 1,
			ReshipNewProductID: "p-rep", ReshipNewVariantID: "v-rep", ReshipNewSKUCode: "REP-KIT",
			ReshipNewQuantity:      2,
			ReshipUnitPrice:        "25.50", // 2550 * 2 = 5100 分
			AllowCustomComposition: true,
			ReshipSkuLines:         []orderdto.PackageSkuLine{{SKUCode: "R-A", Qty: 1}, {SKUCode: "R-C", Qty: 3}},
			OperatorID:             5, OperatorName: "cs",
		}, newMemAftersaleOps(state))
		if err != nil {
			t.Fatalf("换品带单价补发失败: %v", err)
		}
		if state.order.Subtotal != 15100 || state.order.Total != 16100 || state.order.BaseTotal != 16100 {
			t.Fatalf("带单价补发应按 unitPrice*qty(+5100) 计入总额: sub=%d total=%d base=%d", state.order.Subtotal, state.order.Total, state.order.BaseTotal)
		}
		if len(state.items) != 2 {
			t.Fatalf("应写入补发行，实际 %d", len(state.items))
		}
		reshipRow := state.items[1]
		if !reshipRow.IsReship || reshipRow.ReshipSourceItemID == nil || *reshipRow.ReshipSourceItemID != 1 || reshipRow.SKU != "REP-KIT" || reshipRow.UnitPrice != 2550 || reshipRow.LineTotal != 5100 {
			t.Fatalf("换品补发行异常: %+v", reshipRow)
		}
		// 出库单按自定义套餐组件展开：R-A × (1*2=2), R-C × (3*2=6)。
		if len(state.outbounds) != 1 || len(state.outbounds[0].Lines) != 2 ||
			state.outbounds[0].Lines[0].SKUCode != "R-A" || state.outbounds[0].Lines[0].Quantity != 2 ||
			state.outbounds[0].Lines[1].SKUCode != "R-C" || state.outbounds[0].Lines[1].Quantity != 6 {
			t.Fatalf("自定义套餐组件出库明细异常: %+v", state.outbounds[0].Lines)
		}
		if gotRev := reshipSnapshotRevenue(state.returns[0].ReshipItems); gotRev != 5100 {
			t.Fatalf("补发快照收入 = %d，期望 5100", gotRev)
		}
	})

	t.Run("完结冻结订单补发不改原冻结订单头并写入补发行", func(t *testing.T) {
		frozenAt := time.Now().UTC()
		state := &memAftersaleState{
			order: ordermodel.OrderEntity{
				ID: 32, ProjectID: "proj-1", OrderNo: "ORD-32", Status: ordermodel.OrderStatusCompleted,
				FrozenAt: &frozenAt, Currency: "CNY", Subtotal: 10000, Total: 10000, BaseTotal: 10000,
			},
			items: []*ordermodel.OrderItemEntity{
				{ID: 1, OrderID: 32, ProductID: "p-1", VariantID: "v-1", SKU: "OLD-1", Quantity: 1},
			},
			nextItemID: 1,
		}
		_, err := svc.createAftersaleWithOps(context.Background(), &orderdto.AftersaleCreateForm{
			ProjectID: "proj-1", OrderID: 32, ServiceType: afterReship, Reason: "完结后补发",
			AttachmentIDs: []int64{33}, ReshipNewProductID: "p-rep", ReshipNewVariantID: "v-rep", ReshipNewSKUCode: "REP-KIT",
			ReshipNewQuantity: 1, ReshipUnitPrice: "10.00",
		}, newMemAftersaleOps(state))
		if err != nil {
			t.Fatalf("完结后补发失败: %v", err)
		}
		if state.order.Total != 10000 || len(state.items) != 2 || !state.items[1].IsReship {
			t.Fatalf("完结后补发不应改冻结原单头且应写入补发行: total=%d items=%d", state.order.Total, len(state.items))
		}
	})
}

type manualCompositionInventory struct {
	inventorycontract.InventoryService
}

func (manualCompositionInventory) ActiveSKUCodes(_ context.Context, _ string, codes []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, code := range codes {
		out[code] = true
	}
	return out, nil
}
