package orderservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryenums "go_wp/internal/module/inventory/enums"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/facing"
)

func TestReserveOrderDraftAllowUnreservedSwitch(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()

	newDraft := func(allowUnreserved bool) *orderDraft {
		return &orderDraft{
			projectID:       "proj-1",
			allowUnreserved: allowUnreserved,
			now:             now,
			head: &ordermodel.OrderEntity{
				ID:            101,
				ProjectID:     "proj-1",
				OrderNo:       "GWP202612260001",
				Status:        ordermodel.OrderStatusPending,
				ReserveStatus: ordermodel.ReserveStatusReserved,
				CreatedVia:    ordermodel.CreatedViaAdmin,
				CreateBy:      7,
			},
			items: []*ordermodel.OrderItemEntity{
				{
					ID:        1,
					ProductID: "prod-1",
					VariantID: "var-1",
					SKU:       "SKU-A",
					Quantity:  2,
					SKULines:  ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "SKU-A", Qty: 1}, {SKUCode: "SKU-B", Qty: 2}}),
				},
			},
		}
	}

	t.Run("默认关闭 allow_unreserved_order 时缺货保持原有回滚行为", func(t *testing.T) {
		draft := newDraft(false)
		patched := false
		logged := false
		err := reserveOrderDraftWithOps(ctx, nil, draft, draftReserveOps{
			reserve: func(_ context.Context, _ *gorm.DB, _ *inventorycontract.ReserveStockReq) error {
				return inventoryenums.Err(inventoryenums.ErrStockInsufficient)
			},
			patchOrder: func(_ context.Context, _ *gorm.DB, _ string, _ uint64, _ map[string]any) error {
				patched = true
				return nil
			},
			createLog: func(_ context.Context, _ *gorm.DB, _ *ordermodel.OrderStatusLogEntity) error {
				logged = true
				return nil
			},
		})
		if err == nil || facing.KeyOf(err) != orderenums.ErrStockInsufficient {
			t.Fatalf("默认关闭应返回库存不足错误以回滚建单，实际: %v", err)
		}
		if patched || logged {
			t.Fatalf("默认关闭回滚路径不应写异常状态或日志: patched=%v logged=%v", patched, logged)
		}
	})

	t.Run("开启 allow_unreserved_order 时缺货保留订单并记录 failed、缺货 SKU 与日志", func(t *testing.T) {
		draft := newDraft(true)
		var spSaved, spRolled string
		var gotPatch map[string]any
		var gotLog *ordermodel.OrderStatusLogEntity

		err := reserveOrderDraftWithOps(ctx, nil, draft, draftReserveOps{
			reserve: func(_ context.Context, _ *gorm.DB, _ *inventorycontract.ReserveStockReq) error {
				return inventoryenums.Err(inventoryenums.ErrStockInsufficient)
			},
			savePoint: func(_ *gorm.DB, name string) error {
				spSaved = name
				return nil
			},
			rollbackTo: func(_ *gorm.DB, name string) error {
				spRolled = name
				return nil
			},
			patchOrder: func(_ context.Context, _ *gorm.DB, _ string, _ uint64, fields map[string]any) error {
				gotPatch = fields
				return nil
			},
			createLog: func(_ context.Context, _ *gorm.DB, e *ordermodel.OrderStatusLogEntity) error {
				gotLog = e
				return nil
			},
		})
		if err != nil {
			t.Fatalf("开启缺货保留订单后不应阻断建单，实际: %v", err)
		}
		if spSaved != spOrderReserve || spRolled != spOrderReserve {
			t.Fatalf("应使用保存点隔离预占失败: saved=%q rolled=%q", spSaved, spRolled)
		}
		if draft.head.ReserveStatus != ordermodel.ReserveStatusFailed {
			t.Fatalf("订单预占状态应置为 failed，实际: %q", draft.head.ReserveStatus)
		}
		if gotPatch["reserve_status"] != ordermodel.ReserveStatusFailed {
			t.Fatalf("PatchOrderTx 未写入 failed: %+v", gotPatch)
		}
		gotSKUs := ParseMissingSKUsFromFulfillError(draft.head.FulfillError)
		wantSKUs := []string{"SKU-A", "SKU-B"}
		if !reflect.DeepEqual(gotSKUs, wantSKUs) {
			t.Fatalf("解析缺货 SKU 期望 %v，实际 %v（原文=%q）", wantSKUs, gotSKUs, draft.head.FulfillError)
		}
		if gotLog == nil || !strings.Contains(gotLog.Remark, "SKU-A") || !strings.Contains(gotLog.Remark, "SKU-B") {
			t.Fatalf("应记录含缺货 SKU 的状态日志，实际: %+v", gotLog)
		}
		resp := toOrderResp(draft.head)
		if resp.ReserveStatus != ordermodel.ReserveStatusFailed || !reflect.DeepEqual(resp.MissingSKUs, wantSKUs) {
			t.Fatalf("OrderResp 应带出预占状态与解析后的 MissingSKUs: %+v", resp)
		}
	})

	t.Run("开启开关但遇非缺货系统错误仍回滚", func(t *testing.T) {
		draft := newDraft(true)
		err := reserveOrderDraftWithOps(ctx, nil, draft, draftReserveOps{
			reserve: func(_ context.Context, _ *gorm.DB, _ *inventorycontract.ReserveStockReq) error {
				return errors.New("connection reset by peer")
			},
			patchOrder: func(_ context.Context, _ *gorm.DB, _ string, _ uint64, _ map[string]any) error {
				t.Fatal("系统错误不应标记为缺货保留")
				return nil
			},
			createLog: func(_ context.Context, _ *gorm.DB, _ *ordermodel.OrderStatusLogEntity) error {
				t.Fatal("系统错误不应写缺货日志")
				return nil
			},
		})
		if err == nil {
			t.Fatal("系统错误应返回失败以回滚")
		}
	})

	t.Run("Excel 导入显式勾选 AllowUnreserved 传递到草稿且默认关闭", func(t *testing.T) {
		svc := &Service{
			product: &stubOrderImportProduct{
				snaps: map[string]*productcontract.VariantSnapshot{
					"v-1": {
						ProductID: "p-1", VariantID: "v-1", ProductName: "T恤",
						SKU: "SKU-IMP-1", Price: 1990, Enabled: true,
					},
				},
			},
		}
		var captured []*preparedImportOrder
		_, err := svc.commitOrderImportWithRunner(ctx, &orderdto.OrderImportCommitReq{
			ProjectID:       "proj-1",
			OrderMode:       orderdto.OrderImportModeSelf,
			AllowUnreserved: true,
			Orders: []orderdto.OrderImportCommitOrder{
				{
					SheetName:     "S1",
					CustomerName:  "张三",
					CustomerEmail: "a@example.com",
					Items:         []orderdto.OrderImportCommitItem{{VariantID: "v-1", Quantity: 1}},
				},
			},
		}, func(_ context.Context, _ string, prepared []*preparedImportOrder) ([]*usercontract.GuestAccountMail, error) {
			captured = prepared
			return nil, nil
		})
		if err != nil {
			t.Fatalf("导入失败: %v", err)
		}
		if len(captured) != 1 || !captured[0].draft.allowUnreserved {
			t.Fatalf("勾选 AllowUnreserved 后草稿应开启容错预占: %+v", captured)
		}
	})
}

type fakeRetryReserveStore struct {
	order            *ordermodel.OrderEntity
	items            []*ordermodel.OrderItemEntity
	reserveErr       error
	reserveCalled    int
	lastReserveReq   *inventorycontract.ReserveStockReq
	txCommitted      bool
	txRolledBack     bool
	savePointCalled  bool
	rollbackSPCalled bool
	patchedFields    map[string]any
	logs             []*ordermodel.OrderStatusLogEntity
	autoDispatchOn   bool
	autoDispatchedID uint64
	autoDispatchCnt  int
}

func (f *fakeRetryReserveStore) Transaction(_ context.Context, fn func(tx *gorm.DB) error) error {
	if err := fn(nil); err != nil {
		f.txRolledBack = true
		return err
	}
	f.txCommitted = true
	return nil
}

func (f *fakeRetryReserveStore) LockOrderTx(_ context.Context, _ *gorm.DB, _ string, _ uint64) (*ordermodel.OrderEntity, error) {
	return f.order, nil
}

func (f *fakeRetryReserveStore) ListItemsTx(_ context.Context, _ *gorm.DB, _ uint64) ([]*ordermodel.OrderItemEntity, error) {
	return f.items, nil
}

func (f *fakeRetryReserveStore) SavePoint(_ *gorm.DB, _ string) error {
	f.savePointCalled = true
	return nil
}

func (f *fakeRetryReserveStore) RollbackTo(_ *gorm.DB, _ string) error {
	f.rollbackSPCalled = true
	return nil
}

func (f *fakeRetryReserveStore) ReserveStockTx(_ context.Context, _ *gorm.DB, req *inventorycontract.ReserveStockReq) error {
	f.reserveCalled++
	f.lastReserveReq = req
	return f.reserveErr
}

func (f *fakeRetryReserveStore) PatchOrderTx(_ context.Context, _ *gorm.DB, _ string, _ uint64, fields map[string]any) error {
	f.patchedFields = fields
	if rs, ok := fields["reserve_status"].(string); ok {
		f.order.ReserveStatus = rs
	}
	if fe, ok := fields["fulfill_error"].(string); ok {
		f.order.FulfillError = fe
	}
	return nil
}

func (f *fakeRetryReserveStore) CreateLogTx(_ context.Context, _ *gorm.DB, e *ordermodel.OrderStatusLogEntity) error {
	f.logs = append(f.logs, e)
	return nil
}

func (f *fakeRetryReserveStore) AutoDispatchEnabled(_ context.Context, _ string) bool {
	return f.autoDispatchOn
}

func (f *fakeRetryReserveStore) TryAutoDispatch(_ context.Context, _ string, orderID uint64, _ uint64, _ string) error {
	f.autoDispatchCnt++
	f.autoDispatchedID = orderID
	return nil
}

func TestRetryReserve(t *testing.T) {
	ctx := context.Background()
	sampleItems := []*ordermodel.OrderItemEntity{
		{
			ID:        11,
			ProductID: "prod-1",
			VariantID: "var-1",
			SKU:       "SKU-R1",
			Quantity:  2,
			SKULines:  ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "SKU-R1", Qty: 1}, {SKUCode: "SKU-R2", Qty: 3}}),
		},
	}

	t.Run("重试预占成功：置为 reserved、清空 fulfill_error、写日志，并在 paid+开启自动推仓时触发推仓", func(t *testing.T) {
		st := &fakeRetryReserveStore{
			order: &ordermodel.OrderEntity{
				ID:            201,
				ProjectID:     "proj-1",
				OrderNo:       "GWP202612260201",
				Status:        ordermodel.OrderStatusPaid,
				ReserveStatus: ordermodel.ReserveStatusFailed,
				FulfillError:  "库存不足，预占失败；缺货 SKU：SKU-R1",
			},
			items:          sampleItems,
			autoDispatchOn: true,
		}
		if err := retryReserveWithStore(ctx, st, "proj-1", 201, 9, "alice"); err != nil {
			t.Fatalf("期望成功，实际: %v", err)
		}
		if !st.txCommitted || st.reserveCalled != 1 {
			t.Fatalf("应提交事务并调用预占一次: committed=%v reserveCalled=%d", st.txCommitted, st.reserveCalled)
		}
		if len(st.lastReserveReq.Lines) != 2 || st.lastReserveReq.Lines[0].Quantity != 2 || st.lastReserveReq.Lines[1].Quantity != 6 {
			t.Fatalf("应按订单行 sku_lines 乘以件数预占: %+v", st.lastReserveReq.Lines)
		}
		if st.order.ReserveStatus != ordermodel.ReserveStatusReserved || st.order.FulfillError != "" {
			t.Fatalf("预占成功后应恢复状态并清空异常原因: %+v", st.order)
		}
		if len(st.logs) != 1 || st.logs[0].Remark != "重试库存预占成功" {
			t.Fatalf("应记录预占成功日志: %+v", st.logs)
		}
		if st.autoDispatchCnt != 1 || st.autoDispatchedID != 201 {
			t.Fatalf("已支付且开启自动推仓时应触发 TryAutoDispatch: cnt=%d id=%d", st.autoDispatchCnt, st.autoDispatchedID)
		}
	})

	t.Run("重试仍缺货：事务内提交最新缺货 SKU 原因并返回面向用户的业务错误", func(t *testing.T) {
		st := &fakeRetryReserveStore{
			order: &ordermodel.OrderEntity{
				ID:            202,
				ProjectID:     "proj-1",
				OrderNo:       "GWP202612260202",
				Status:        ordermodel.OrderStatusPending,
				ReserveStatus: ordermodel.ReserveStatusFailed,
				FulfillError:  "旧原因",
			},
			items:      sampleItems,
			reserveErr: inventoryenums.Err(inventoryenums.ErrStockInsufficient),
		}
		err := retryReserveWithStore(ctx, st, "proj-1", 202, 9, "alice")
		if err == nil || facing.KeyOf(err) != orderenums.ErrStockInsufficient {
			t.Fatalf("应返回面向用户的库存不足错误，实际: %v", err)
		}
		if !st.txCommitted || !st.savePointCalled || !st.rollbackSPCalled {
			t.Fatalf("缺货写回必须回滚预占保存点并提交最新原因: committed=%v sp=%v rb=%v", st.txCommitted, st.savePointCalled, st.rollbackSPCalled)
		}
		if st.order.ReserveStatus != ordermodel.ReserveStatusFailed {
			t.Fatalf("仍应保持 failed，实际: %q", st.order.ReserveStatus)
		}
		gotSKUs := ParseMissingSKUsFromFulfillError(st.order.FulfillError)
		if !reflect.DeepEqual(gotSKUs, []string{"SKU-R1", "SKU-R2"}) {
			t.Fatalf("应写回最新缺货 SKU 编码: %q", st.order.FulfillError)
		}
		if st.autoDispatchCnt != 0 {
			t.Fatalf("预占失败不得触发自动推仓")
		}
	})

	t.Run("已预占订单幂等返回成功且不重复预占", func(t *testing.T) {
		st := &fakeRetryReserveStore{
			order: &ordermodel.OrderEntity{
				ID:            203,
				ProjectID:     "proj-1",
				OrderNo:       "GWP202612260203",
				Status:        ordermodel.OrderStatusPaid,
				ReserveStatus: ordermodel.ReserveStatusReserved,
			},
			items:          sampleItems,
			autoDispatchOn: true,
		}
		if err := retryReserveWithStore(ctx, st, "proj-1", 203, 9, "alice"); err != nil {
			t.Fatalf("已预占应幂等返回 nil，实际: %v", err)
		}
		if st.reserveCalled != 0 || st.patchedFields != nil || st.autoDispatchCnt != 0 {
			t.Fatalf("幂等分支不应重复预占或修改订单: reserveCalled=%d patch=%+v auto=%d", st.reserveCalled, st.patchedFields, st.autoDispatchCnt)
		}
	})

	t.Run("已取消/已退款/已完结/已冻结订单禁止重试预占", func(t *testing.T) {
		frozenAt := time.Now().UTC()
		cases := []struct {
			name   string
			status string
			frozen *time.Time
			want   string
		}{
			{name: "已取消", status: ordermodel.OrderStatusCancelled, want: orderenums.ErrStatusTransition},
			{name: "已退款", status: ordermodel.OrderStatusRefunded, want: orderenums.ErrStatusTransition},
			{name: "已完结", status: ordermodel.OrderStatusCompleted, want: orderenums.ErrStatusTransition},
			{name: "已冻结", status: ordermodel.OrderStatusPaid, frozen: &frozenAt, want: orderenums.ErrOrderFrozen},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				st := &fakeRetryReserveStore{
					order: &ordermodel.OrderEntity{
						ID:            204,
						ProjectID:     "proj-1",
						OrderNo:       "GWP202612260204",
						Status:        tc.status,
						ReserveStatus: ordermodel.ReserveStatusFailed,
						FrozenAt:      tc.frozen,
					},
					items: sampleItems,
				}
				err := retryReserveWithStore(ctx, st, "proj-1", 204, 9, "alice")
				if err == nil || facing.KeyOf(err) != tc.want {
					t.Fatalf("%s 期望错误 %s，实际: %v", tc.name, tc.want, err)
				}
				if st.reserveCalled != 0 {
					t.Fatalf("%s 不应触发库存预占", tc.name)
				}
			})
		}
	})

	t.Run("抽屉视图组装缺货原因为空时回退提取订单行 SKU", func(t *testing.T) {
		head := &ordermodel.OrderEntity{
			ID:            205,
			ProjectID:     "proj-1",
			OrderNo:       "GWP202612260205",
			Status:        ordermodel.OrderStatusPending,
			ReserveStatus: ordermodel.ReserveStatusFailed,
			FulfillError:  "库存不足，预占失败",
		}
		view := buildOrderReserveDrawerResp("proj-1", head, sampleItems)
		if !view.CanRetry || !reflect.DeepEqual(view.MissingSKUs, []string{"SKU-R1", "SKU-R2"}) {
			t.Fatalf("抽屉视图应提供可重试状态与订单行 SKU 兜底: %+v", view)
		}
	})
}

type fakeAutoDispatchStore struct {
	order          *ordermodel.OrderEntity
	items          []*ordermodel.OrderItemEntity
	plans          []*ordermodel.PackagePlanEntity
	progress       shipmentProgress
	skusNormal     bool
	checkerSupport bool
	checkedSKUs    []string
	outboundDraft  *inventorycontract.OutboundDraft
	createdPlans   []*ordermodel.PackagePlanEntity
	createdItems   []*ordermodel.PackagePlanItemEntity
	patchedFields  map[string]any
	logs           []*ordermodel.OrderStatusLogEntity
	notified       bool
}

func (f *fakeAutoDispatchStore) GetOrder(_ context.Context, _ string, _ uint64) (*ordermodel.OrderEntity, error) {
	return f.order, nil
}

func (f *fakeAutoDispatchStore) ListItems(_ context.Context, _ uint64) ([]*ordermodel.OrderItemEntity, error) {
	return f.items, nil
}

func (f *fakeAutoDispatchStore) AllSKUsNormal(_ context.Context, _ string, skuCodes []string) (bool, bool, error) {
	f.checkedSKUs = append([]string(nil), skuCodes...)
	return f.skusNormal, f.checkerSupport, nil
}

func (f *fakeAutoDispatchStore) Transaction(_ context.Context, fn func(tx *gorm.DB) error) error {
	return fn(nil)
}

func (f *fakeAutoDispatchStore) LockOrderTx(_ context.Context, _ *gorm.DB, _ string, _ uint64) (*ordermodel.OrderEntity, error) {
	return f.order, nil
}

func (f *fakeAutoDispatchStore) ListPackagePlansTx(_ context.Context, _ *gorm.DB, _ string, _ uint64) ([]*ordermodel.PackagePlanEntity, error) {
	return f.plans, nil
}

func (f *fakeAutoDispatchStore) ListItemsTx(_ context.Context, _ *gorm.DB, _ uint64) ([]*ordermodel.OrderItemEntity, error) {
	return f.items, nil
}

func (f *fakeAutoDispatchStore) ShipmentProgressTx(_ context.Context, _ *gorm.DB, _ string, _ uint64) (shipmentProgress, error) {
	if f.progress.allocated == nil {
		return shipmentProgress{allocated: map[uint64]int{}, shipped: map[uint64]int{}, latest: map[uint64]string{}}, nil
	}
	return f.progress, nil
}

func (f *fakeAutoDispatchStore) CreateOutboundTx(_ context.Context, _ *gorm.DB, draft *inventorycontract.OutboundDraft) error {
	f.outboundDraft = draft
	return nil
}

func (f *fakeAutoDispatchStore) CreatePackagePlansTx(_ context.Context, _ *gorm.DB, plans []*ordermodel.PackagePlanEntity, items []*ordermodel.PackagePlanItemEntity) error {
	f.createdPlans = append(f.createdPlans, plans...)
	f.createdItems = append(f.createdItems, items...)
	return nil
}

func (f *fakeAutoDispatchStore) PatchOrderTx(_ context.Context, _ *gorm.DB, _ string, _ uint64, fields map[string]any) error {
	f.patchedFields = fields
	if s, ok := fields["status"].(string); ok {
		f.order.Status = s
	}
	return nil
}

func (f *fakeAutoDispatchStore) CreateLogTx(_ context.Context, _ *gorm.DB, e *ordermodel.OrderStatusLogEntity) error {
	f.logs = append(f.logs, e)
	return nil
}

func (f *fakeAutoDispatchStore) NotifyReadyToShip(_ context.Context, _ string, _ uint64) {
	f.notified = true
}

func TestTryAutoDispatch(t *testing.T) {
	ctx := context.Background()
	baseItems := []*ordermodel.OrderItemEntity{
		{
			ID:          31,
			ProductName: "经典卫衣",
			VariantLabel: "黑色 / L",
			SKU:         "SKU-AUTO-1",
			Quantity:    2,
			SKULines:    ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "SKU-AUTO-1", Qty: 1}}),
		},
		{
			ID:          32,
			ProductName: "礼盒套装",
			SKU:         "BUNDLE-1",
			Quantity:    1,
			SKULines:    ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: "SKU-AUTO-2", Qty: 2}}),
		},
	}

	t.Run("已支付且已预占且仓库 SKU 正常时自动生成 1 号包、建待发包并转 ready_to_ship", func(t *testing.T) {
		st := &fakeAutoDispatchStore{
			order: &ordermodel.OrderEntity{
				ID:            301,
				ProjectID:     "proj-1",
				OrderNo:       "GWP202612260301",
				Status:        ordermodel.OrderStatusPaid,
				ReserveStatus: ordermodel.ReserveStatusReserved,
				Currency:      "USD",
				ShipName:      "Alice",
				ShipAddress:   "123 Main St",
			},
			items:          baseItems,
			skusNormal:     true,
			checkerSupport: true,
		}
		if err := tryAutoDispatchWithStore(ctx, st, "proj-1", 301, 5, "ops"); err != nil {
			t.Fatalf("期望自动推仓成功，实际: %v", err)
		}
		if !reflect.DeepEqual(st.checkedSKUs, []string{"SKU-AUTO-1", "SKU-AUTO-2"}) {
			t.Fatalf("应校验全部展开 SKU，实际: %v", st.checkedSKUs)
		}
		if len(st.createdPlans) != 1 || st.createdPlans[0].PackageNo != 1 || st.createdPlans[0].OutboundSourceRef != "GWP202612260301/P1" {
			t.Fatalf("应生成默认 1 号包裹方案: %+v", st.createdPlans)
		}
		if len(st.createdItems) != 2 || st.createdItems[0].Quantity != 2 || st.createdItems[1].Quantity != 2-1 {
			t.Fatalf("包裹明细应包含全量未分配订单行: %+v", st.createdItems)
		}
		if st.outboundDraft == nil || st.outboundDraft.SourceRef != "GWP202612260301/P1" || st.outboundDraft.ReservationRef != "GWP202612260301" || len(st.outboundDraft.Lines) != 2 {
			t.Fatalf("应调用 CreateOutboundTx 创建待发包: %+v", st.outboundDraft)
		}
		if st.order.Status != ordermodel.OrderStatusReadyToShip {
			t.Fatalf("订单状态应推进为 ready_to_ship，实际: %q", st.order.Status)
		}
		if len(st.logs) != 1 || st.logs[0].Remark != autoDispatchLogRemark || st.logs[0].ToStatus != ordermodel.OrderStatusReadyToShip {
			t.Fatalf("应写库存充足自动推仓状态日志: %+v", st.logs)
		}
		if !st.notified {
			t.Fatal("推仓成功后应触发待出库状态通知")
		}
	})

	t.Run("仓库 SKU 或仓库停用（AllSKUsNormal=false）时不自动推仓", func(t *testing.T) {
		st := &fakeAutoDispatchStore{
			order: &ordermodel.OrderEntity{
				ID:            302,
				ProjectID:     "proj-1",
				OrderNo:       "GWP202612260302",
				Status:        ordermodel.OrderStatusPaid,
				ReserveStatus: ordermodel.ReserveStatusReserved,
			},
			items:          baseItems,
			skusNormal:     false,
			checkerSupport: true,
		}
		if err := tryAutoDispatchWithStore(ctx, st, "proj-1", 302, 5, "ops"); err != nil {
			t.Fatalf("仓库 SKU 异常时应静默跳过而非报错，实际: %v", err)
		}
		if st.outboundDraft != nil || len(st.createdPlans) != 0 || st.order.Status != ordermodel.OrderStatusPaid {
			t.Fatalf("SKU/仓库停用时不得自动推仓: status=%q plans=%d outbound=%v", st.order.Status, len(st.createdPlans), st.outboundDraft)
		}
	})

	t.Run("已有有效分包方案时不重复自动推仓", func(t *testing.T) {
		st := &fakeAutoDispatchStore{
			order: &ordermodel.OrderEntity{
				ID:            303,
				ProjectID:     "proj-1",
				OrderNo:       "GWP202612260303",
				Status:        ordermodel.OrderStatusPaid,
				ReserveStatus: ordermodel.ReserveStatusReserved,
			},
			items: baseItems,
			plans: []*ordermodel.PackagePlanEntity{
				{ID: "plan-1", PackageNo: 1, Status: "planned"},
			},
			skusNormal:     true,
			checkerSupport: true,
		}
		if err := tryAutoDispatchWithStore(ctx, st, "proj-1", 303, 5, "ops"); err != nil {
			t.Fatalf("已有有效分包应跳过，实际: %v", err)
		}
		if st.outboundDraft != nil || len(st.createdPlans) != 0 {
			t.Fatalf("已有有效分包不应再建待发包")
		}
	})

	t.Run("非已支付或预占异常订单不自动推仓", func(t *testing.T) {
		for _, tc := range []struct {
			status  string
			reserve string
		}{
			{status: ordermodel.OrderStatusPending, reserve: ordermodel.ReserveStatusReserved},
			{status: ordermodel.OrderStatusPaid, reserve: ordermodel.ReserveStatusFailed},
		} {
			st := &fakeAutoDispatchStore{
				order: &ordermodel.OrderEntity{
					ID:            304,
					ProjectID:     "proj-1",
					OrderNo:       "GWP202612260304",
					Status:        tc.status,
					ReserveStatus: tc.reserve,
				},
				items:          baseItems,
				skusNormal:     true,
				checkerSupport: true,
			}
			if err := tryAutoDispatchWithStore(ctx, st, "proj-1", 304, 5, "ops"); err != nil {
				t.Fatalf("不满足前置条件应静默跳过，实际: %v", err)
			}
			if st.outboundDraft != nil || len(st.createdPlans) != 0 {
				t.Fatalf("status=%s reserve=%s 不应自动推仓", tc.status, tc.reserve)
			}
		}
	})
}
