package feature

import (
	"context"
	"database/sql"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	productdto "go_wp/internal/module/product/dto"

	"go_wp/public/schema"
)

func movementUnitCostOfBatch(t *testing.T, f *invFixture, batchID string) *float64 {
	t.Helper()
	var cost sql.NullFloat64
	if err := f.db.Raw("SELECT unit_cost FROM inventory_stock_movements WHERE batch_id = ?",
		batchID).Scan(&cost).Error; err != nil {
		t.Fatalf("读流水 unit_cost 失败: %v", err)
	}
	if !cost.Valid {
		return nil
	}
	value := cost.Float64
	return &value
}

func setStockCostByChange(t *testing.T, f *invFixture, p *productdto.ProductResp, v *productdto.VariantResp,
	warehouseID string, cost float64) string {
	t.Helper()
	res, err := f.inventory.ChangeStock(context.Background(), &inventorydto.ChangeStockReq{
		ProjectID: f.projectID, Direction: inventoryenums.DirectionIn, ReasonCode: "purchase_in",
		SourceType: "manual", SourceRef: "PO-COST",
		Lines: []inventorydto.StockChangeLineReq{{
			VariantID: v.ID, ProductID: p.ID, SKUCode: v.SKUCode,
			WarehouseID: warehouseID, Quantity: 1, CostPrice: floatPtr(cost),
		}},
	})
	if err != nil {
		t.Fatalf("写成本（入库 1 件 %v）失败: %v", cost, err)
	}
	return res.BatchID
}

func TestResolveVariantWarehouseCostsBothPaths(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	def := f.createWarehouse(t, "SZ", "默认仓", true)
	second := f.createWarehouse(t, "SH", "第二仓", false)

	p := mustProduct(t, f, "CostPath")
	v := f.firstVariant(t, p.ID)

	setStockCostByChange(t, f, p, v, def.ID, 3.50)
	setStockCostByChange(t, f, p, v, second.ID, 7.20)

	other := mustSecondVariant(t, f, p.ID)

	got, err := f.inventory.ResolveVariantWarehouseCosts(ctx, f.projectID, []inventorydto.VariantWarehouseCostRef{
		{VariantID: v.ID},
		{VariantID: v.ID, WarehouseID: second.ID},
		{VariantID: other.ID},
	})
	if err != nil {
		t.Fatalf("解析归属仓成本失败: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("应返回 3 行结果，实际 %d", len(got))
	}
	if got[0].WarehouseID != def.ID {
		t.Fatalf("留空应解析到默认仓 %s，实际 %s", def.ID, got[0].WarehouseID)
	}
	if got[0].CostPrice == nil || *got[0].CostPrice != 3.50 {
		t.Fatalf("默认仓成本应为 3.50，实际 %v", got[0].CostPrice)
	}
	if got[1].WarehouseID != second.ID {
		t.Fatalf("显式仓应原样返回 %s，实际 %s", second.ID, got[1].WarehouseID)
	}
	if got[1].CostPrice == nil || *got[1].CostPrice != 7.20 {
		t.Fatalf("显式仓成本应为 7.20，实际 %v", got[1].CostPrice)
	}

	if got[2].CostPrice != nil {
		t.Fatalf("未核算的变体应返回 nil，实际 %v", *got[2].CostPrice)
	}
}

func TestMovementUnitCostIsSnapshotOfOutboundCost(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "默认仓", true)
	p := mustProduct(t, f, "CostTrace")
	v := f.firstVariant(t, p.ID)

	inRes, err := f.inventory.ChangeStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID: f.projectID, Direction: inventoryenums.DirectionIn, ReasonCode: "purchase_in",
		SourceType: "manual", SourceRef: "PO-10",
		Lines: []inventorydto.StockChangeLineReq{{
			VariantID: v.ID, ProductID: p.ID, SKUCode: v.SKUCode,
			WarehouseID: wh.ID, Quantity: 10, CostPrice: floatPtr(5.00),
		}},
	})
	if err != nil {
		t.Fatalf("入库 10 件（带成本 5.00）失败: %v", err)
	}
	if got := movementUnitCostOfBatch(t, f, inRes.BatchID); got == nil || *got != 5.00 {
		t.Fatalf("入库流水的 unit_cost 应为本次显式成本 5.00，实际 %v", got)
	}

	outRes, err := f.inventory.ChangeStock(ctx, &inventorydto.ChangeStockReq{
		ProjectID: f.projectID, Direction: inventoryenums.DirectionOut, ReasonCode: "sale_out",
		SourceType: "order", SourceRef: "SO-1",
		Lines: []inventorydto.StockChangeLineReq{{
			VariantID: v.ID, ProductID: p.ID, SKUCode: v.SKUCode,
			WarehouseID: wh.ID, Quantity: 3,
		}},
	})
	if err != nil {
		t.Fatalf("出库 3 件失败: %v", err)
	}
	if got := movementUnitCostOfBatch(t, f, outRes.BatchID); got == nil || *got != 5.00 {
		t.Fatalf("出库流水的 unit_cost 应为扣减时的库存行成本 5.00，实际 %v", got)
	}

	setStockCostByChange(t, f, p, v, wh.ID, 9.00)
	if got := stockCostIn(t, f, v.ID, wh.ID); got == nil || *got != 9.00 {
		t.Fatalf("库存行成本应已被改为 9.00，实际 %v", got)
	}
	if got := movementUnitCostOfBatch(t, f, outRes.BatchID); got == nil || *got != 5.00 {
		t.Fatalf("改价后历史出库流水的 unit_cost 必须仍是 5.00，实际 %v", got)
	}
}

func TestCostSnapshotMigrationAppliesIdempotently(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}

	if err := schema.Apply(f.db); err != nil {
		t.Fatalf("载入 schema 失败（幂等性被破坏）: %v", err)
	}
	// 阶段 E：order_items 不再存成本（成本经仓库出库单单位成本快照承载），
	// 这里改为断言该列已下线、且出库单明细保留冻结单位成本快照列。
	var orderCostColumns int
	if err := f.db.Raw("SELECT COUNT(*) FROM information_schema.columns " +
		"WHERE table_schema = current_schema() AND table_name = 'order_items' AND column_name = 'cost_price'").
		Scan(&orderCostColumns).Error; err != nil {
		t.Fatalf("读 order_items 结构失败: %v", err)
	}
	if orderCostColumns != 0 {
		t.Fatalf("order_items.cost_price 应已下线（订单域经出库单快照承载成本）")
	}
	var snapColumns int
	if err := f.db.Raw("SELECT COUNT(*) FROM information_schema.columns " +
		"WHERE table_schema = current_schema() AND table_name = 'inventory_outbound_order_items' " +
		"AND column_name = 'unit_cost_snapshot'").
		Scan(&snapColumns).Error; err != nil {
		t.Fatalf("读 inventory_outbound_order_items 结构失败: %v", err)
	}
	if snapColumns != 1 {
		t.Fatalf("inventory_outbound_order_items.unit_cost_snapshot 应存在（冻结成本快照）")
	}
	var unitCostType string
	if err := f.db.Raw("SELECT data_type FROM information_schema.columns " +
		"WHERE table_schema = current_schema() AND table_name = 'inventory_stock_movements' AND column_name = 'unit_cost'").
		Row().Scan(&unitCostType); err != nil {
		t.Fatalf("读 inventory_stock_movements.unit_cost 结构失败: %v", err)
	}
	if unitCostType != "numeric" {
		t.Fatalf("inventory_stock_movements.unit_cost 应为 numeric，实际 %s", unitCostType)
	}
}

func TestVariantHasStockMovementGuard(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "默认仓", true)
	p := mustProduct(t, f, "Guard")
	used := f.firstVariant(t, p.ID)
	untouched := mustSecondVariant(t, f, p.ID)

	if got, err := f.inventory.VariantHasStockMovement(ctx, f.projectID, untouched.ID); err != nil || got {
		t.Fatalf("没有流水的变体应返回 false，实际 %v（err=%v）", got, err)
	}

	changeIn(t, f, p, used, wh.ID, 4, "purchase_in")

	usedHas, err := f.inventory.VariantHasStockMovement(ctx, f.projectID, used.ID)
	if err != nil {
		t.Fatalf("查流水失败: %v", err)
	}
	if !usedHas {
		t.Fatalf("有过流水的变体应返回 true")
	}

	if got, err := f.inventory.VariantHasStockMovement(ctx, f.projectID, untouched.ID); err != nil || got {
		t.Fatalf("另一个变体应仍为 false，实际 %v（err=%v）", got, err)
	}
}
