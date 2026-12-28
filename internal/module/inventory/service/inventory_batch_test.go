package inventoryservice_test

import (
	"context"
	"math"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventoryservice "go_wp/internal/module/inventory/service"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

// 编译期断言：*inventoryservice.Service 完整实现 BatchInventoryPort。
var _ inventorycontract.BatchInventoryPort = (*inventoryservice.Service)(nil)

type batchTestProjectResolver struct {
	projectID string
}

func (r batchTestProjectResolver) ResolveProjectID(_ context.Context, explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return strings.TrimSpace(explicit), nil
	}
	return r.projectID, nil
}

func setupBatchServicePG(t *testing.T) (*gorm.DB, *inventoryservice.Service, string, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "批次库存测试工程")
	svc := inventoryservice.NewService(db, batchTestProjectResolver{projectID: projectID}, "", nil)

	ctx := context.Background()
	sellable := true
	wh, err := svc.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: projectID,
		Code:      "SZ01",
		Name:      "深圳主仓",
		Type:      inventoryenums.WarehouseTypeSelf,
		Sellable:  &sellable,
	})
	if err != nil {
		t.Fatalf("创建测试仓失败: %v", err)
	}
	if err := svc.SaveInventorySettings(ctx, projectID, &inventorydto.InventorySettingsReq{
		AlertEnabled:       true,
		DefaultLeadDays:    7,
		DefaultSafetyDays:  3,
		ReplenishCycleDays: 14,
		OverstockDays:      60,
		StatWindowDays:     30,
		MinHistoryDays:     7,
		RequireShipVoucher: false,
	}, "op-1", "测试员"); err != nil {
		t.Fatalf("初始化仓库设置失败: %v", err)
	}
	return db, svc, projectID, wh.ID
}

func seedStockRowPG(t *testing.T, svc *inventoryservice.Service, projectID, warehouseID, skuCode string, qty int, cost float64) *inventorydto.StockResp {
	t.Helper()
	c := cost
	st, err := svc.CreateStock(context.Background(), &inventorydto.CreateStockReq{
		ProjectID:     projectID,
		WarehouseID:   warehouseID,
		SKUCode:       skuCode,
		Name:          "测试货品 " + skuCode,
		TrackQuantity: true,
		Quantity:      qty,
		CostPrice:     &c,
		OperatorID:    "op-1",
		OperatorName:  "测试员",
	})
	if err != nil {
		t.Fatalf("创建库存行失败: %v", err)
	}
	return st
}

func TestBatchKernel_CreateFIFOAndExplicitPicksAndLegacyFallback(t *testing.T) {
	db, svc, projectID, whID := setupBatchServicePG(t)
	ctx := context.Background()

	st := seedStockRowPG(t, svc, projectID, whID, "SKU-FIFO", 30, 15.0)
	t1 := time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 1, 15, 8, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 1, 20, 8, 0, 0, 0, time.UTC)

	var b1, b2, b3 *inventorydto.InventoryBatchItemResp
	fx := 2.0
	if err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		b1, err = svc.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: st.ID, SKUCode: "SKU-FIFO",
			SourceType: "purchase", SourceRef: "PO-001", ReceivedAt: t1,
			Quantity: 10, Currency: "USD", FXRate: &fx, UnitCost: 4.0, UnitFreight: 1.0,
		})
		if err != nil {
			return err
		}
		b2, err = svc.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: st.ID, SKUCode: "SKU-FIFO",
			SourceType: "purchase", SourceRef: "PO-002", ReceivedAt: t2,
			Quantity: 10, Currency: "CNY", UnitCost: 20.0, UnitFreight: 0, BaseUnitCost: 20.0,
		})
		if err != nil {
			return err
		}
		b3, err = svc.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: st.ID, SKUCode: "SKU-FIFO",
			SourceType: "purchase", SourceRef: "PO-003", ReceivedAt: t3,
			Quantity: 10, Currency: "CNY", UnitCost: 30.0, UnitFreight: 0, BaseUnitCost: 30.0,
		})
		return err
	}); err != nil {
		t.Fatalf("建批失败: %v", err)
	}
	if !regexp.MustCompile(`^BAT-20260110-[0-9A-F]{6}$`).MatchString(b1.BatchNo) {
		t.Fatalf("批次号格式不符合规范: %s", b1.BatchNo)
	}
	if math.Abs(b1.BaseUnitCost-10.0) > 1e-4 {
		t.Fatalf("外币+运费折算主币成本期望 (4+1)*2=10，实际 %v", b1.BaseUnitCost)
	}

	// 1. FIFO 多批顺次扣减 15 件：耗尽 b1 (10@10) + 扣 b2 (5@20) -> 总成本 200，均价 13.3333
	var fifoRes *inventorydto.DeductBatchResult
	if err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		fifoRes, err = svc.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
			ProjectID: projectID, WarehouseID: whID, SKUCode: "SKU-FIFO",
			ActionType: "outbound", RefType: "outbound_order", RefID: "OUT-TEST-1",
			Quantity: 15,
		})
		return err
	}); err != nil {
		t.Fatalf("FIFO 扣减失败: %v", err)
	}
	if len(fifoRes.Allocations) != 2 ||
		fifoRes.Allocations[0].BatchID != b1.ID || fifoRes.Allocations[0].Quantity != 10 ||
		fifoRes.Allocations[1].BatchID != b2.ID || fifoRes.Allocations[1].Quantity != 5 {
		t.Fatalf("FIFO 扣减明细不符合预期: %+v", fifoRes.Allocations)
	}
	if math.Abs(fifoRes.TotalBaseCost-200.0) > 1e-4 || math.Abs(fifoRes.AvgBaseUnitCost-13.3333) > 1e-4 {
		t.Fatalf("FIFO 成本计算异常: total=%v avg=%v", fifoRes.TotalBaseCost, fifoRes.AvgBaseUnitCost)
	}

	// 校验可用批次列表：b1 已耗尽不应出现，顺序应为 b2(余5) -> b3(余10)
	active, err := svc.ListActiveBatchesBySKU(ctx, projectID, whID, "SKU-FIFO")
	if err != nil {
		t.Fatalf("查询可用批次失败: %v", err)
	}
	if len(active) != 2 || active[0].ID != b2.ID || active[0].RemainingQuantity != 5 || active[1].ID != b3.ID || active[1].RemainingQuantity != 10 {
		t.Fatalf("可用批次列表不符合 FIFO 预期: %+v", active)
	}

	// 2. 指定批次扣减：跳过 b2 直接从 b3 扣 4 件（@30 -> 120）
	var pickRes *inventorydto.DeductBatchResult
	if err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		pickRes, err = svc.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
			ProjectID: projectID, WarehouseID: whID, SKUCode: "SKU-FIFO",
			ActionType: "outbound", RefType: "outbound_order", RefID: "OUT-TEST-2",
			Quantity: 4,
			Picks:    []inventorydto.BatchAllocationPick{{BatchID: b3.ID, Quantity: 4}},
		})
		return err
	}); err != nil {
		t.Fatalf("指定批次扣减失败: %v", err)
	}
	if len(pickRes.Allocations) != 1 || pickRes.Allocations[0].BatchID != b3.ID || math.Abs(pickRes.TotalBaseCost-120.0) > 1e-4 {
		t.Fatalf("指定批次扣减结果异常: %+v", pickRes)
	}

	// 超出指定批次余量应拒绝
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := svc.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
			ProjectID: projectID, WarehouseID: whID, SKUCode: "SKU-FIFO",
			ActionType: "outbound", RefType: "outbound_order", RefID: "OUT-TEST-OVER",
			Quantity: 9,
			Picks:    []inventorydto.BatchAllocationPick{{BatchID: b3.ID, Quantity: 9}},
		})
		return err
	}); err == nil {
		t.Fatal("指定批次余量不足时应报错")
	}

	// 3. 老数据缺批回退：新建在库 20、均价 15 的老数据 SKU，仅建 5 件 @ 10 的批次，FIFO 扣 12 件 -> 5@10 + 7@15 = 155
	legacy := seedStockRowPG(t, svc, projectID, whID, "SKU-LEGACY", 20, 15.0)
	var legacyRes *inventorydto.DeductBatchResult
	if err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := svc.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: legacy.ID, SKUCode: "SKU-LEGACY",
			SourceType: "manual", Quantity: 5, UnitCost: 10.0, BaseUnitCost: 10.0,
		}); err != nil {
			return err
		}
		var err error
		legacyRes, err = svc.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
			ProjectID: projectID, WarehouseID: whID, SKUCode: "SKU-LEGACY",
			ActionType: "outbound", RefType: "outbound_order", RefID: "OUT-LEGACY-1",
			Quantity: 12,
		})
		return err
	}); err != nil {
		t.Fatalf("老数据缺批回退应优雅成功，实际失败: %v", err)
	}
	if legacyRes.TotalQuantity != 12 || len(legacyRes.Allocations) != 1 || math.Abs(legacyRes.TotalBaseCost-155.0) > 1e-4 {
		t.Fatalf("老数据缺批回退结果异常: %+v", legacyRes)
	}

	// 4. 校验批量批次摘要查询（零 N+1）
	sums, err := svc.BatchSummariesByStockIDs(ctx, projectID, []string{st.ID, legacy.ID})
	if err != nil {
		t.Fatalf("BatchSummariesByStockIDs 失败: %v", err)
	}
	if sums[st.ID].ActiveBatchCount != 2 || sums[st.ID].TotalBatchRemaining != 11 || sums[st.ID].EarliestBatchNo != b2.BatchNo || sums[st.ID].LatestBatchNo != b3.BatchNo {
		t.Fatalf("SKU-FIFO 批次摘要异常: %+v", sums[st.ID])
	}
	if sums[legacy.ID].ActiveBatchCount != 0 || sums[legacy.ID].TotalBatchRemaining != 0 {
		t.Fatalf("SKU-LEGACY 批次摘要应无活跃批: %+v", sums[legacy.ID])
	}
	page, err := svc.ListStockSKURowsPage(ctx, &inventorydto.ListWarehouseSKUReq{ProjectID: projectID, IDs: []string{st.ID, legacy.ID}, Size: 10})
	if err != nil || len(page.Rows) != 2 {
		t.Fatalf("仓库 SKU 分页 %v %v", page, err)
	}
	for _, row := range page.Rows {
		want, ok := sums[row.ID]
		if ok != (row.BatchSummary != nil) || ok && row.BatchSummary.LatestBatchNo != want.LatestBatchNo {
			t.Fatalf("行与批次不匹配 %s %+v", row.ID, row.BatchSummary)
		}
	}
}

func TestBatchKernel_ReturnToOriginalBatchAndFallback(t *testing.T) {
	db, svc, projectID, whID := setupBatchServicePG(t)
	ctx := context.Background()

	st := seedStockRowPG(t, svc, projectID, whID, "SKU-RET", 20, 12.0)
	t1 := time.Date(2026, 2, 1, 8, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 2, 8, 0, 0, 0, time.UTC)
	var b1, b2 *inventorydto.InventoryBatchItemResp
	if err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		b1, err = svc.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: st.ID, SKUCode: "SKU-RET",
			SourceType: "purchase", ReceivedAt: t1, Quantity: 6, UnitCost: 10.0, BaseUnitCost: 10.0,
		})
		if err != nil {
			return err
		}
		b2, err = svc.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: st.ID, SKUCode: "SKU-RET",
			SourceType: "purchase", ReceivedAt: t2, Quantity: 6, UnitCost: 20.0, BaseUnitCost: 20.0,
		})
		if err != nil {
			return err
		}
		// 出库 10 件：b1 耗尽 6 件，b2 扣 4 件
		_, err = svc.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
			ProjectID: projectID, WarehouseID: whID, SKUCode: "SKU-RET",
			ActionType: "outbound", RefType: "outbound_order", RefID: "ORD-RET-1",
			Quantity: 10,
		})
		return err
	}); err != nil {
		t.Fatalf("准备出库批次失败: %v", err)
	}

	// 退回 5 件：按 6:4 比例加回 b1(+3) 与 b2(+2)，b1 恢复 active
	var retRes *inventorydto.DeductBatchResult
	if err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		retRes, err = svc.ReturnToBatchTx(ctx, tx, &inventorydto.ReturnToBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: st.ID, SKUCode: "SKU-RET",
			SourceRef: "ORD-RET-1", RefType: "return_inbound", RefID: "RIN-1",
			Quantity: 5, FallbackCost: 99.0,
		})
		return err
	}); err != nil {
		t.Fatalf("原批退货失败: %v", err)
	}
	if len(retRes.Allocations) != 2 || retRes.Allocations[0].BatchID != b1.ID || retRes.Allocations[0].Quantity != 3 ||
		retRes.Allocations[1].BatchID != b2.ID || retRes.Allocations[1].Quantity != 2 {
		t.Fatalf("原批退货分配异常: %+v", retRes.Allocations)
	}
	if math.Abs(retRes.TotalBaseCost-70.0) > 1e-4 {
		t.Fatalf("原批退货成本期望 3*10+2*20=70，实际 %v", retRes.TotalBaseCost)
	}

	// 无原批来源时按 FallbackCost 新建退货批
	var fbRes *inventorydto.DeductBatchResult
	if err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		fbRes, err = svc.ReturnToBatchTx(ctx, tx, &inventorydto.ReturnToBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: st.ID, SKUCode: "SKU-RET",
			SourceRef: "UNKNOWN-ORDER", RefType: "return_inbound", RefID: "RIN-2",
			Quantity: 3, FallbackCost: 18.5,
		})
		return err
	}); err != nil {
		t.Fatalf("兜底退货建批失败: %v", err)
	}
	if len(fbRes.Allocations) != 1 || math.Abs(fbRes.TotalBaseCost-55.5) > 1e-4 {
		t.Fatalf("兜底退货结果异常: %+v", fbRes)
	}
}

func TestBatchKernel_OutboundShipAndReverseRespectsFreezeGuard(t *testing.T) {
	db, svc, projectID, whID := setupBatchServicePG(t)
	ctx := context.Background()

	// 先建 0 库存再通过两批入库建立 10 件在库（4@10 + 6@20），保证在库与批次一致
	st := seedStockRowPG(t, svc, projectID, whID, "SKU-REV", 0, 10.0)
	c1, c2 := 10.0, 20.0
	if _, err := svc.ChangeStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID: projectID, WarehouseID: whID, Direction: inventoryenums.DirectionIn,
		ReasonCode: "purchase_in", SourceType: inventoryenums.MovementSourceInventoryPage,
		Lines: []inventorydto.StockChangeLineReq{{SKUCode: "SKU-REV", WarehouseID: whID, Quantity: 4, CostPrice: &c1}},
	}); err != nil {
		t.Fatalf("第一批入库失败: %v", err)
	}
	if _, err := svc.ChangeStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID: projectID, WarehouseID: whID, Direction: inventoryenums.DirectionIn,
		ReasonCode: "purchase_in", SourceType: inventoryenums.MovementSourceInventoryPage,
		Lines: []inventorydto.StockChangeLineReq{{SKUCode: "SKU-REV", WarehouseID: whID, Quantity: 6, CostPrice: &c2}},
	}); err != nil {
		t.Fatalf("第二批入库失败: %v", err)
	}

	// 创建出库单并按 FIFO 发包 6 件（4@10 + 2@20 = 80，加权均价 13.3333）
	outbound, err := svc.CreateOutboundOrder(ctx, &inventorydto.CreateOutboundReq{
		ProjectID: projectID,
		SourceRef: "ORD-SHIP-REV-1",
		Lines:     []inventorydto.OutboundLineReq{{ProductName: "测试茶", VariantLabel: "500g", SKUCode: "SKU-REV", Quantity: 6}},
	})
	if err != nil {
		t.Fatalf("创建出库单失败: %v", err)
	}
	shipped, err := svc.ShipOutbound(ctx, &inventorydto.ShipOutboundReq{
		ProjectID:     projectID,
		ID:            outbound.ID,
		CarrierName:   "SF",
		TrackingNo:    "SF123456",
		ItemID:        []string{outbound.Items[0].ID},
		ItemWarehouse: []string{whID},
		ItemShipQty:   []string{"6"},
		OperatorID:    "op-1",
		OperatorName:  "发包员",
	})
	if err != nil {
		t.Fatalf("发包失败: %v", err)
	}
	if shipped.Status != "shipped" || shipped.Items[0].UnitCostSnapshotText != "13.33" {
		t.Fatalf("发包后成本快照应冻结为实际 FIFO 均价 13.33，实际: status=%s cost=%s", shipped.Status, shipped.Items[0].UnitCostSnapshotText)
	}

	stAfterShip, err := svc.GetStock(ctx, &inventorydto.GetStockReq{ProjectID: projectID, ID: st.ID})
	if err != nil || stAfterShip.Quantity != 4 {
		t.Fatalf("发包后在库期望 4，实际 %+v err=%v", stAfterShip, err)
	}

	// 执行发货冲销：严格不 UPDATE 已冻结的 inventory_outbound_orders 行（遵守 doc_freeze_guard）
	adj, err := svc.ReverseOutbound(ctx, &inventorydto.ReverseOutboundReq{
		ProjectID:    projectID,
		OutboundID:   outbound.ID,
		Reason:       "错发商品需冲销重发",
		OperatorID:   "op-2",
		OperatorName: "仓管主管",
	})
	if err != nil {
		t.Fatalf("发货冲销失败: %v", err)
	}
	if adj.AdjustType != "outbound_reverse" || adj.QuantityDelta != 6 || math.Abs(adj.CostDelta-(-80.0)) > 1e-4 {
		t.Fatalf("冲销审计单内容异常: %+v", adj)
	}

	// 验证在库恢复为 10，活跃批次恢复为 2 批共 10 件
	stAfterRev, err := svc.GetStock(ctx, &inventorydto.GetStockReq{ProjectID: projectID, ID: st.ID})
	if err != nil || stAfterRev.Quantity != 10 {
		t.Fatalf("冲销后在库期望 10，实际 %+v err=%v", stAfterRev, err)
	}
	batchesAfterRev, err := svc.ListActiveBatchesBySKU(ctx, projectID, whID, "SKU-REV")
	if err != nil || len(batchesAfterRev) != 2 || batchesAfterRev[0].RemainingQuantity != 4 || batchesAfterRev[1].RemainingQuantity != 6 {
		t.Fatalf("冲销后批次余量应完整恢复 4/6，实际 %+v err=%v", batchesAfterRev, err)
	}
	// 验证已冻结出库单行未被篡改
	var statusInDB string
	if err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		return tx.Table("inventory_outbound_orders").Select("status").Where("id = ?", outbound.ID).Scan(&statusInDB).Error
	}); err != nil || statusInDB != "shipped" {
		t.Fatalf("已冻结出库单行不得被篡改，实际 status=%s err=%v", statusInDB, err)
	}

	// 验证防重复冲销
	if _, err := svc.ReverseOutbound(ctx, &inventorydto.ReverseOutboundReq{
		ProjectID: projectID, OutboundID: outbound.ID, Reason: "重复冲销测试",
	}); err == nil {
		t.Fatal("重复冲销同一出库单应被拒绝")
	}

	// 验证 OutboundBatchDetail 返回已冲销状态与 4 条流水（2 outbound + 2 reverse_in）
	allocs, adjs, isRev, canRev, err := svc.OutboundBatchDetail(ctx, projectID, outbound.ID, shipped.Status)
	if err != nil || !isRev || canRev || len(allocs) != 4 || len(adjs) != 1 {
		t.Fatalf("OutboundBatchDetail 异常: allocs=%d adjs=%d isRev=%v canRev=%v err=%v", len(allocs), len(adjs), isRev, canRev, err)
	}
}

func TestBatchReconcileAndRepairAndExplicitCostAdjustment(t *testing.T) {
	db, svc, projectID, whID := setupBatchServicePG(t)
	ctx := context.Background()

	// 场景 A：在库 10 > 批次余量 0（老数据缺批）
	stOver := seedStockRowPG(t, svc, projectID, whID, "SKU-REC-PLUS", 10, 12.5)
	// 场景 B：在库 4 < 批次余量 9（批次多出 5 件）
	stUnder := seedStockRowPG(t, svc, projectID, whID, "SKU-REC-MINUS", 4, 8.0)
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := svc.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
			ProjectID: projectID, WarehouseID: whID, StockID: stUnder.ID, SKUCode: "SKU-REC-MINUS",
			SourceType: "manual", Quantity: 9, UnitCost: 8.0, BaseUnitCost: 8.0,
		})
		return err
	}); err != nil {
		t.Fatalf("准备超额批次失败: %v", err)
	}

	mismatches, err := svc.ReconcileBatchStocks(ctx, projectID)
	if err != nil {
		t.Fatalf("对账巡检失败: %v", err)
	}
	if len(mismatches) != 2 {
		t.Fatalf("期望发现 2 条差异，实际 %+v", mismatches)
	}

	// 一键修复场景 A（补建平账批 +10）
	adjPlus, err := svc.RepairBatchMismatch(ctx, projectID, stOver.ID, "期初历史平账", "op-1", "测试员")
	if err != nil || adjPlus == nil || adjPlus.AdjustType != "batch_reconcile" || adjPlus.QuantityDelta != 10 || math.Abs(adjPlus.CostDelta-125.0) > 1e-4 {
		t.Fatalf("平账补批失败: adj=%+v err=%v", adjPlus, err)
	}
	// 一键修复场景 B（FIFO 核销多余批次 -5）
	adjMinus, err := svc.RepairBatchMismatch(ctx, projectID, stUnder.ID, "核销多余批次", "op-1", "测试员")
	if err != nil || adjMinus == nil || adjMinus.AdjustType != "batch_reconcile" || adjMinus.QuantityDelta != -5 || math.Abs(adjMinus.CostDelta-(-40.0)) > 1e-4 {
		t.Fatalf("平账核销失败: adj=%+v err=%v", adjMinus, err)
	}

	// 再次对账应 0 差异
	after, err := svc.ReconcileBatchStocks(ctx, projectID)
	if err != nil || len(after) != 0 {
		t.Fatalf("修复后期望 0 差异，实际 %+v err=%v", after, err)
	}
	// 对已平账行再次调用 RepairBatchMismatch 应幂等返回 nil
	if noop, err := svc.RepairBatchMismatch(ctx, projectID, stOver.ID, "重复平账", "op-1", "测试员"); err != nil || noop != nil {
		t.Fatalf("已平账行重复修复应幂等返回 nil，实际 (%+v, %v)", noop, err)
	}

	// 显式成本调整单写入与查询
	orderAdj, err := svc.CreateOrderCostAdjustment(ctx, &inventorydto.OrderCostAdjustReq{
		ProjectID:    projectID,
		RefType:      "order",
		RefID:        "ORD-COST-99",
		SKUCode:      "SKU-REC-PLUS",
		CostDelta:    -15.25,
		Currency:     "CNY",
		Reason:       "供应商事后返利冲减订单成本",
		OperatorID:   "op-9",
		OperatorName: "财务审核",
	})
	if err != nil || orderAdj == nil || orderAdj.AdjustType != "order_cost_adjust" || !strings.HasPrefix(orderAdj.AdjustmentNo, "CADJ-") {
		t.Fatalf("显式成本调整失败: %+v err=%v", orderAdj, err)
	}
	list, err := svc.ListCostAdjustmentsByRef(ctx, projectID, "order", "ORD-COST-99")
	if err != nil || len(list) != 1 || list[0].ID != orderAdj.ID || math.Abs(list[0].CostDelta-(-15.25)) > 1e-4 {
		t.Fatalf("查询显式成本调整单异常: %+v err=%v", list, err)
	}
}

func TestBatchAutoSyncOnBatchChangeAndStockImport(t *testing.T) {
	_, svc, projectID, whID := setupBatchServicePG(t)
	ctx := context.Background()

	st := seedStockRowPG(t, svc, projectID, whID, "SKU-SYNC", 0, 25.0)

	// 1. BatchChangeStock 入库 +8、出库 -3 -> 剩余 5，对账应 0 差异
	if _, err := svc.BatchChangeStock(ctx, &inventorydto.BatchChangeStockReq{
		ProjectID:  projectID,
		Direction:  inventoryenums.DirectionIn,
		ReasonCode: "purchase_in",
		Items:      []inventorydto.BatchChangeStockItemReq{{StockID: st.ID, Quantity: 8}},
	}); err != nil {
		t.Fatalf("BatchChangeStock 入库失败: %v", err)
	}
	if _, err := svc.BatchChangeStock(ctx, &inventorydto.BatchChangeStockReq{
		ProjectID:  projectID,
		Direction:  inventoryenums.DirectionOut,
		ReasonCode: "damage_out",
		Items:      []inventorydto.BatchChangeStockItemReq{{StockID: st.ID, Quantity: 3}},
	}); err != nil {
		t.Fatalf("BatchChangeStock 出库失败: %v", err)
	}

	// 2. CommitStockImport 盘盈到 9 (+4) 再盘亏到 6 (-3) -> 剩余 6，对账应 0 差异
	if _, err := svc.CommitStockImport(ctx, &inventorydto.StockImportCommitReq{
		ProjectID:   projectID,
		WarehouseID: whID,
		Rows:        []inventorydto.StockImportCommitRow{{StockID: st.ID, SKUCode: "SKU-SYNC", TargetQuantity: 9}},
	}); err != nil {
		t.Fatalf("CommitStockImport 盘盈失败: %v", err)
	}
	if _, err := svc.CommitStockImport(ctx, &inventorydto.StockImportCommitReq{
		ProjectID:   projectID,
		WarehouseID: whID,
		Rows:        []inventorydto.StockImportCommitRow{{StockID: st.ID, SKUCode: "SKU-SYNC", TargetQuantity: 6}},
	}); err != nil {
		t.Fatalf("CommitStockImport 盘亏失败: %v", err)
	}

	mismatches, err := svc.ReconcileBatchStocks(ctx, projectID)
	if err != nil || len(mismatches) != 0 {
		t.Fatalf("批量变动与批量导入后期望 0 对账差异，实际 %+v err=%v", mismatches, err)
	}
	detail, err := svc.GetStockBatchDetail(ctx, projectID, st.ID)
	if err != nil || detail.TotalBatchRemaining != 6 || detail.HasMismatch {
		t.Fatalf("批次详情抽屉数据异常: %+v err=%v", detail, err)
	}
}
