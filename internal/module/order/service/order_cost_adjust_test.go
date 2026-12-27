package orderservice

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	"go_wp/pkg/facing"
)

type fakeOrderBatchPort struct {
	adjustCalls  []*inventorycontract.OrderCostAdjustReq
	reverseCalls []*inventorycontract.ReverseOutboundReq
	byRef        map[string][]inventorycontract.CostAdjustmentItemResp
}

func (f *fakeOrderBatchPort) CreateInboundBatchTx(context.Context, *gorm.DB, *inventorycontract.CreateInboundBatchReq) (*inventorycontract.InventoryBatchItemResp, error) {
	return nil, nil
}
func (f *fakeOrderBatchPort) DeductBatchTx(context.Context, *gorm.DB, *inventorycontract.DeductBatchReq) (*inventorycontract.DeductBatchResult, error) {
	return nil, nil
}
func (f *fakeOrderBatchPort) ReturnToBatchTx(context.Context, *gorm.DB, *inventorycontract.ReturnToBatchReq) (*inventorycontract.DeductBatchResult, error) {
	return nil, nil
}
func (f *fakeOrderBatchPort) ListActiveBatchesBySKU(context.Context, string, string, string) ([]inventorycontract.InventoryBatchItemResp, error) {
	return nil, nil
}

func (f *fakeOrderBatchPort) ReverseOutbound(_ context.Context, req *inventorycontract.ReverseOutboundReq) (*inventorycontract.CostAdjustmentItemResp, error) {
	cp := *req
	f.reverseCalls = append(f.reverseCalls, &cp)
	item := inventorycontract.CostAdjustmentItemResp{
		ID:           "adj-rev-1",
		AdjustmentNo: "ADJ-REV-001",
		AdjustType:   "outbound_reverse",
		RefType:      "outbound_order",
		RefID:        req.OutboundID,
		Reason:       req.Reason,
		OperatorName: req.OperatorName,
		CreateTime:   time.Now().UTC(),
	}
	if f.byRef == nil {
		f.byRef = map[string][]inventorycontract.CostAdjustmentItemResp{}
	}
	key := "outbound_order|" + req.OutboundID
	f.byRef[key] = append(f.byRef[key], item)
	return &item, nil
}

func (f *fakeOrderBatchPort) CreateOrderCostAdjustment(_ context.Context, req *inventorycontract.OrderCostAdjustReq) (*inventorycontract.CostAdjustmentItemResp, error) {
	cp := *req
	f.adjustCalls = append(f.adjustCalls, &cp)
	item := inventorycontract.CostAdjustmentItemResp{
		ID:           "adj-cost-1",
		AdjustmentNo: "ADJ-COST-001",
		AdjustType:   "order_cost_adjust",
		RefType:      req.RefType,
		RefID:        req.RefID,
		SKUCode:      req.SKUCode,
		CostDelta:    req.CostDelta,
		Currency:     req.Currency,
		Reason:       req.Reason,
		OperatorName: req.OperatorName,
		CreateTime:   time.Now().UTC(),
	}
	if f.byRef == nil {
		f.byRef = map[string][]inventorycontract.CostAdjustmentItemResp{}
	}
	key := req.RefType + "|" + req.RefID
	f.byRef[key] = append(f.byRef[key], item)
	return &item, nil
}

func (f *fakeOrderBatchPort) ListCostAdjustmentsByRef(_ context.Context, _, refType, refID string) ([]inventorycontract.CostAdjustmentItemResp, error) {
	if f.byRef == nil {
		return nil, nil
	}
	return append([]inventorycontract.CostAdjustmentItemResp(nil), f.byRef[refType+"|"+refID]...), nil
}

type memCostAdjustEnv struct {
	order     ordermodel.OrderEntity
	plans     []*ordermodel.PackagePlanEntity
	outbounds map[string]*inventorycontract.OutboundOrderResp
	logs      []*ordermodel.OrderStatusLogEntity
	bp        *fakeOrderBatchPort
}

func (e *memCostAdjustEnv) ops() orderCostAdjustOps {
	return orderCostAdjustOps{
		resolveProject: func(_ context.Context, _ uint64, explicit string) (string, error) {
			if explicit != "" {
				return explicit, nil
			}
			return e.order.ProjectID, nil
		},
		getOrder: func(_ context.Context, orderID uint64, projectID string) (*ordermodel.OrderEntity, error) {
			if e.order.ID != orderID || e.order.ProjectID != projectID {
				return nil, nil
			}
			cp := e.order
			return &cp, nil
		},
		runTx: func(_ context.Context, fn func(tx *gorm.DB) error) error {
			return fn(nil)
		},
		lockOrder: func(_ context.Context, _ *gorm.DB, projectID string, orderID uint64) (*ordermodel.OrderEntity, error) {
			if e.order.ID != orderID || e.order.ProjectID != projectID {
				return nil, nil
			}
			cp := e.order
			return &cp, nil
		},
		listPackagePlans: func(_ context.Context, _ *gorm.DB, _ string, _ uint64) ([]*ordermodel.PackagePlanEntity, error) {
			return e.plans, nil
		},
		updatePlanStatus: func(_ context.Context, _ *gorm.DB, _, planID, status string) error {
			for _, p := range e.plans {
				if p.ID == planID {
					p.Status = status
				}
			}
			return nil
		},
		patchOrder: func(_ context.Context, _ *gorm.DB, _ string, _ uint64, fields map[string]any) error {
			if st, ok := fields["status"].(string); ok {
				e.order.Status = st
			}
			return nil
		},
		createLog: func(_ context.Context, _ *gorm.DB, log *ordermodel.OrderStatusLogEntity) error {
			cp := *log
			e.logs = append(e.logs, &cp)
			return nil
		},
		getOutbound: func(_ context.Context, req *inventorycontract.OutboundOrderIDReq) (*inventorycontract.OutboundOrderResp, error) {
			return e.outbounds[req.ID], nil
		},
		listOutbounds: func(_ context.Context, req *inventorycontract.OutboundOrderQuery) (*inventorycontract.OutboundOrderPageResp, error) {
			list := make([]*inventorycontract.OutboundOrderResp, 0, len(e.outbounds))
			for _, ob := range e.outbounds {
				if req.Keyword == "" || strings.Contains(ob.SourceRef, req.Keyword) {
					list = append(list, ob)
				}
			}
			return &inventorycontract.OutboundOrderPageResp{List: list}, nil
		},
		batchPort: e.bp,
	}
}

func TestOrderCostAdjustmentCreateAndList(t *testing.T) {
	svc := &Service{}
	bp := &fakeOrderBatchPort{}
	env := &memCostAdjustEnv{
		order: ordermodel.OrderEntity{
			ID: 101, ProjectID: "proj-1", OrderNo: "ORD-20261226-001",
			Status: ordermodel.OrderStatusShipped, Currency: "USD", FXBaseCode: "CNY",
		},
		outbounds: map[string]*inventorycontract.OutboundOrderResp{
			"ob-1": {ID: "ob-1", Code: "OUT-001", SourceRef: "ORD-20261226-001/P1", Status: "shipped"},
		},
		bp: bp,
	}

	// 缺原因拒绝。
	if _, err := svc.createOrderCostAdjustmentWithOps(context.Background(), &OrderCostAdjustReq{
		ProjectID: "proj-1", OrderID: 101, CostDelta: 12.5, Reason: "   ",
	}, env.ops()); facing.KeyOf(err) != orderenums.ErrInvalidParam {
		t.Fatalf("缺原因应返回 %s，实际 %v", orderenums.ErrInvalidParam, err)
	}

	// 零金额或 NaN 拒绝。
	if _, err := svc.createOrderCostAdjustmentWithOps(context.Background(), &OrderCostAdjustReq{
		ProjectID: "proj-1", OrderID: 101, CostDelta: math.NaN(), Reason: "补差",
	}, env.ops()); facing.KeyOf(err) != orderenums.ErrInvalidParam {
		t.Fatalf("NaN 应返回 %s，实际 %v", orderenums.ErrInvalidParam, err)
	}

	// 跨工程归属不匹配拒绝。
	if _, err := svc.createOrderCostAdjustmentWithOps(context.Background(), &OrderCostAdjustReq{
		ProjectID: "proj-other", OrderID: 101, CostDelta: 12.5, Reason: "补差",
	}, env.ops()); facing.KeyOf(err) != orderenums.ErrOrderNotFound {
		t.Fatalf("跨工程应返回 %s，实际 %v", orderenums.ErrOrderNotFound, err)
	}

	// 正常创建显式成本调整单。
	adj, err := svc.createOrderCostAdjustmentWithOps(context.Background(), &OrderCostAdjustReq{
		ProjectID:    "proj-1",
		OrderID:      101,
		SKUCode:      "sku-a",
		CostDelta:    18.5,
		Reason:       "供应商补开运费差价",
		OperatorID:   9,
		OperatorName: "finance",
	}, env.ops())
	if err != nil {
		t.Fatalf("创建显式成本调整失败: %v", err)
	}
	if adj.RefType != "order" || adj.RefID != "ORD-20261226-001" || adj.SKUCode != "SKU-A" || adj.Currency != "CNY" {
		t.Fatalf("成本调整回执异常: %+v", adj)
	}
	if len(env.logs) != 1 || !strings.Contains(env.logs[0].Remark, "显式成本调整") {
		t.Fatalf("应写入 1 条订单操作日志，实际 %+v", env.logs)
	}

	// 再追加一条出库冲销单，汇总查询应同时返回订单调整单与出库冲销单。
	bp.byRef["outbound_order|ob-1"] = []inventorycontract.CostAdjustmentItemResp{
		{ID: "adj-rev-9", AdjustmentNo: "ADJ-REV-009", AdjustType: "outbound_reverse", RefType: "outbound_order", RefID: "ob-1", CreateTime: time.Now().Add(time.Second)},
	}
	list, err := svc.listOrderCostAdjustmentsWithOps(context.Background(), "proj-1", 101, env.ops())
	if err != nil {
		t.Fatalf("汇总查询失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("期望汇总 2 条记录，实际 %d: %+v", len(list), list)
	}
}

func TestOrderCostAdjustmentReverseOutboundAndCrossOrderDeny(t *testing.T) {
	svc := &Service{}
	bp := &fakeOrderBatchPort{}
	env := &memCostAdjustEnv{
		order: ordermodel.OrderEntity{
			ID: 202, ProjectID: "proj-1", OrderNo: "ORD-202",
			Status: ordermodel.OrderStatusShipped, Currency: "CNY",
		},
		plans: []*ordermodel.PackagePlanEntity{
			{ID: "plan-1", ProjectID: "proj-1", OrderID: 202, PackageNo: 1, Status: "packed", OutboundSourceRef: "ORD-202/P1"},
		},
		outbounds: map[string]*inventorycontract.OutboundOrderResp{
			"ob-own":        {ID: "ob-own", Code: "OUT-OWN", SourceRef: "ORD-202/P1", Status: "shipped"},
			"ob-other":      {ID: "ob-other", Code: "OUT-OTH", SourceRef: "ORD-999/P1", Status: "shipped"},
			"ob-prefixtrap": {ID: "ob-prefixtrap", Code: "OUT-TRAP", SourceRef: "ORD-2020/P1", Status: "shipped"},
		},
		bp: bp,
	}

	// 跨订单出库单必须拒绝（403 ErrActionDenied）。
	for _, foreignID := range []string{"ob-other", "ob-prefixtrap"} {
		if _, err := svc.reverseOrderOutboundWithOps(context.Background(), &ReverseOrderOutboundReq{
			ProjectID:  "proj-1",
			OrderID:    202,
			OutboundID: foreignID,
			Reason:     "尝试越权冲销",
		}, env.ops()); facing.KeyOf(err) != orderenums.ErrActionDenied {
			t.Fatalf("越权出库单 %s 应返回 %s，实际 %v", foreignID, orderenums.ErrActionDenied, err)
		}
	}
	if len(bp.reverseCalls) != 0 {
		t.Fatalf("越权拒绝时绝不能调用 ReverseOutbound，实际调用 %d 次", len(bp.reverseCalls))
	}

	// 合法本单出库单冲销：调用 ReverseOutbound、包裹方案置 cancelled、订单回退 paid、记状态日志。
	adj, err := svc.reverseOrderOutboundWithOps(context.Background(), &ReverseOrderOutboundReq{
		ProjectID:    "proj-1",
		OrderID:      202,
		OutboundID:   "ob-own",
		Reason:       "仓库发错货需重发",
		OperatorID:   12,
		OperatorName: "ops",
	}, env.ops())
	if err != nil {
		t.Fatalf("合法发货冲销失败: %v", err)
	}
	if adj.AdjustType != "outbound_reverse" || len(bp.reverseCalls) != 1 || bp.reverseCalls[0].OutboundID != "ob-own" {
		t.Fatalf("ReverseOutbound 调用异常: adj=%+v calls=%+v", adj, bp.reverseCalls)
	}
	if env.plans[0].Status != "cancelled" {
		t.Fatalf("冲销后包裹方案应置 cancelled 以允许重发，实际 %s", env.plans[0].Status)
	}
	if env.order.Status != ordermodel.OrderStatusPaid {
		t.Fatalf("全部已发包冲销后订单应回退 paid，实际 %s", env.order.Status)
	}
	if len(env.logs) != 1 || !strings.Contains(env.logs[0].Remark, "发货冲销[ORD-202/P1]") {
		t.Fatalf("应记录发货冲销状态日志，实际 %+v", env.logs)
	}
}
