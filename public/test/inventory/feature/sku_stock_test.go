package feature

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryservice "go_wp/internal/module/inventory/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/public/test/support"
)

func newFixture(t *testing.T) (*inventoryservice.Service, *gorm.DB, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil, nil, ""
	}
	support.ApplySchema(t, db)
	projects := projectservice.NewService(db)
	p, err := projects.Create(context.Background(), &projectdto.CreateReq{Name: "库存测试"})
	if err != nil {
		t.Fatalf("建工程: %v", err)
	}
	svc := inventoryservice.NewService(db, projects, "secret", nil)
	return svc, db, p.ID
}

func seedWarehouse(t *testing.T, db *gorm.DB, pid, code string, sellable bool, priority int) string {
	t.Helper()
	var id string
	if err := db.Raw(`INSERT INTO inventory_warehouses (id, project_id, name, code, status, sellable, deduct_priority, sort, is_default, type, config, metadata, create_time, update_time)
		VALUES (gen_random_uuid(), ?, ?, ?, 'active', ?, ?, 0, false, 'self', '{}', '{}', now(), now()) RETURNING id`,
		pid, code, code, sellable, priority).Scan(&id).Error; err != nil {
		t.Fatalf("建仓: %v", err)
	}
	return id
}

func seedStock(t *testing.T, db *gorm.DB, pid, whID, sku string, qty, reserved int) {
	t.Helper()
	if err := db.Exec(`INSERT INTO inventory_stocks (id, project_id, warehouse_id, sku_code, quantity, reserved_quantity, track_quantity, status, remark, metadata, create_time, update_time)
		VALUES (gen_random_uuid(), ?, ?, ?, ?, ?, true, 'active', '', '{}', now(), now())`,
		pid, whID, sku, qty, reserved).Error; err != nil {
		t.Fatalf("建库存行: %v", err)
	}
}

// 多仓合计可售；sellable=false 的仓被排除。
func TestAvailableBySKUExcludesNonSellable(t *testing.T) {
	svc, db, pid := newFixture(t)
	if db == nil {
		return
	}
	w1 := seedWarehouse(t, db, pid, "WH1", true, 10)
	w2 := seedWarehouse(t, db, pid, "WH2", false, 20)
	seedStock(t, db, pid, w1, "SKU-A", 10, 2)
	seedStock(t, db, pid, w2, "SKU-B", 99, 0)
	got, err := svc.AvailableBySKU(context.Background(), pid, []string{"SKU-A", "SKU-B"})
	if err != nil {
		t.Fatalf("可售查询: %v", err)
	}
	if got[0].Available != 8 || got[0].OnHand != 10 || got[0].Reserved != 2 {
		t.Fatalf("SKU-A 可售应为 8/10/2，实际 %+v", got[0])
	}
	if got[1].Available != 0 {
		t.Fatalf("不可售仓不应计入，SKU-B 可售应为 0，实际 %d", got[1].Available)
	}
}

// 跨仓按优先级预占；总量不足整单拒绝。
func TestReserveSplitsByPriority(t *testing.T) {
	svc, db, pid := newFixture(t)
	if db == nil {
		return
	}
	w1 := seedWarehouse(t, db, pid, "WH1", true, 1)
	w2 := seedWarehouse(t, db, pid, "WH2", true, 2)
	seedStock(t, db, pid, w1, "SKU-A", 3, 0)
	seedStock(t, db, pid, w2, "SKU-A", 10, 0)
	res, err := svc.Reserve(context.Background(), inventorycontract.Ref{ProjectID: pid, RefID: "r1"},
		[]inventorycontract.SKULine{{SKUCode: "SKU-A", Quantity: 8}})
	if err != nil {
		t.Fatalf("预占失败: %v", err)
	}
	// 优先级决定每个仓的分配量，写入时按库存 ID 加锁，返回行顺序不固定。
	byWarehouse := make(map[string]int, len(res))
	for _, row := range res {
		if row == nil || row.SKUCode != "SKU-A" {
			t.Fatalf("预占行不符：%+v", row)
		}
		byWarehouse[row.WarehouseID] += row.Quantity
	}
	if len(res) != 2 || byWarehouse[w1] != 3 || byWarehouse[w2] != 5 {
		t.Fatalf("跨仓预占分布不符：WH1=%d WH2=%d，结果 %v", byWarehouse[w1], byWarehouse[w2], byWarehouse)
	}
	// 总量不足整单拒绝。
	if _, err := svc.Reserve(context.Background(), inventorycontract.Ref{ProjectID: pid, RefID: "r2"},
		[]inventorycontract.SKULine{{SKUCode: "SKU-A", Quantity: 100}}); err == nil {
		t.Fatalf("总量不足应整单拒绝")
	}
}

// 三级预警：缺货、低库存、按历史兜底；不预警的 SKU 被跳过。
func TestStockAlertsLevels(t *testing.T) {
	svc, db, pid := newFixture(t)
	if db == nil {
		return
	}
	w1 := seedWarehouse(t, db, pid, "WH1", true, 1)
	// 建 SKU 主档
	for _, code := range []string{"OUT", "LOW", "QUIET", "OLD", "ACTIVE", "NEW"} {
		if err := db.Exec(`INSERT INTO inventory_skus (id, project_id, sku_code, name, alert_disabled, status, create_time, update_time)
			VALUES (gen_random_uuid(), ?, ?, ?, false, 'active', now(), now())`, pid, code, code).Error; err != nil {
			t.Fatalf("建 SKU: %v", err)
		}
	}
	// QUIET 设不预警
	if err := db.Exec(`UPDATE inventory_skus SET alert_disabled=true WHERE sku_code='QUIET'`).Error; err != nil {
		t.Fatal(err)
	}
	seedStock(t, db, pid, w1, "OUT", 0, 0)
	seedStock(t, db, pid, w1, "LOW", 2, 0)
	seedStock(t, db, pid, w1, "QUIET", 0, 0)
	for _, code := range []string{"OLD", "ACTIVE", "NEW"} {
		seedStock(t, db, pid, w1, code, 100, 0)
	}
	for code, age := range map[string]int{"old": 90, "active": 90, "ACTIVE": 1} {
		if err := db.Exec(`INSERT INTO inventory_stock_movements (id, project_id, warehouse_id, sku_code, direction, reason_code, quantity, delta, quantity_before, quantity_after, batch_id, create_time)
 VALUES (gen_random_uuid(), ?, ?, ?, 'out', 'manual_out', 1, -1, 101, 100, gen_random_uuid(), ?)`, pid, w1, code, time.Now().UTC().AddDate(0, 0, -age)).Error; err != nil {
			t.Fatal(err)
		}
	}
	// 给 LOW 造 30 天出库历史，使动态补货点生效。
	for i := 0; i < 30; i++ {
		if err := db.Exec(`INSERT INTO inventory_stock_movements (id, project_id, warehouse_id, sku_code, direction, reason_code, quantity, delta, quantity_before, quantity_after, batch_id, create_time)
			VALUES (gen_random_uuid(), ?, ?, 'LOW', 'out', 'manual_out', 1, -1, 5, 4, gen_random_uuid(), ?)`,
			pid, w1, time.Now().UTC().AddDate(0, 0, -i)).Error; err != nil {
			t.Fatalf("造流水: %v", err)
		}
	}
	alerts, err := svc.StockAlerts(context.Background(), pid)
	if err != nil {
		t.Fatalf("预警查询: %v", err)
	}
	byCode := map[string]string{}
	for _, a := range alerts {
		byCode[a.SKUCode] = a.Level
	}
	if byCode["OLD"] != "over" || byCode["NEW"] != "" || byCode["ACTIVE"] != "" {
		t.Fatalf("积压只取真实历史末次出库，实际 %+v", byCode)
	}
	if byCode["OUT"] != "out" {
		t.Fatalf("OUT 应为缺货，实际 %q", byCode["OUT"])
	}
	if byCode["LOW"] != "low" {
		t.Fatalf("LOW 应为低库存，实际 %q", byCode["LOW"])
	}
	if _, ok := byCode["QUIET"]; ok {
		t.Fatalf("勾选不预警的 SKU 不应出现")
	}
}

// SKU 有库存行后被物理删除应被拒。
func TestDeleteReferencedSKURejected(t *testing.T) {
	svc, db, pid := newFixture(t)
	if db == nil {
		return
	}
	w1 := seedWarehouse(t, db, pid, "WH1", true, 1)
	if _, err := svc.CreateSKU(context.Background(), &inventorydto.CreateSKUReq{
		ProjectID: pid, SKUCode: "USED-1", Name: "被引用",
	}); err != nil {
		t.Fatalf("建 SKU: %v", err)
	}
	seedStock(t, db, pid, w1, "USED-1", 5, 0)
	if err := svc.DeleteSKU(context.Background(), pid, "USED-1"); err == nil {
		t.Fatalf("被库存引用的 SKU 不允许物理删除")
	}
}

// 流水表追加式：直接 UPDATE / DELETE 被触发器拒绝。
func TestMovementAppendOnlyTrigger(t *testing.T) {
	svc, db, pid := newFixture(t)
	if db == nil {
		return
	}
	w1 := seedWarehouse(t, db, pid, "WH1", true, 1)
	seedStock(t, db, pid, w1, "M-1", 5, 0)
	var mvID string
	if err := db.Raw(`INSERT INTO inventory_stock_movements
		(id, project_id, warehouse_id, sku_code, direction, reason_code, quantity, delta, quantity_before, quantity_after, batch_id, create_time)
		VALUES (gen_random_uuid(), ?, ?, 'M-1', 'out', 'manual_out', 1, -1, 5, 4, gen_random_uuid(), now()) RETURNING id`,
		pid, w1).Scan(&mvID).Error; err != nil {
		t.Fatalf("造流水: %v", err)
	}
	if err := db.Exec(`UPDATE inventory_stock_movements SET delta = 0 WHERE id = ?`, mvID).Error; err == nil {
		t.Fatalf("流水 UPDATE 应被触发器拒绝")
	}
	if err := db.Exec(`DELETE FROM inventory_stock_movements WHERE id = ?`, mvID).Error; err == nil {
		t.Fatalf("流水 DELETE 应被触发器拒绝")
	}
	_ = svc
}

// 成本重估：历史流水不变、只影响库存行成本；重估单不可改删。
func TestCostRevaluationKeepsHistory(t *testing.T) {
	svc, db, pid := newFixture(t)
	if db == nil {
		return
	}
	w1 := seedWarehouse(t, db, pid, "WH1", true, 1)
	seedStock(t, db, pid, w1, "REV-1", 10, 0)
	if err := db.Exec(`UPDATE inventory_stocks SET cost_price = 5 WHERE project_id = ? AND sku_code = 'REV-1'`, pid).Error; err != nil {
		t.Fatal(err)
	}
	// 造一条历史流水，成本 5。
	var mvID string
	if err := db.Raw(`INSERT INTO inventory_stock_movements
		(id, project_id, warehouse_id, sku_code, direction, reason_code, quantity, delta, quantity_before, quantity_after, unit_cost, total_cost, batch_id, create_time)
		VALUES (gen_random_uuid(), ?, ?, 'REV-1', 'out', 'manual_out', 2, -2, 10, 8, 5, -10, gen_random_uuid(), now()) RETURNING id`,
		pid, w1).Scan(&mvID).Error; err != nil {
		t.Fatalf("造流水: %v", err)
	}
	// 关闭凭证要求，便于重估。
	if err := svc.SaveInventorySettings(context.Background(), pid, &inventorycontract.InventorySettings{
		AlertEnabled: true, DefaultLeadDays: 7, DefaultSafetyDays: 7,
		ReplenishCycleDays: 30, OverstockDays: 60, RequireRevalVoucher: false,
	}, "1", "tester"); err != nil {
		t.Fatalf("关凭证: %v", err)
	}
	revalID, err := svc.RevalueCost(context.Background(), &inventorycontract.CostRevaluationReq{
		ProjectID: pid, WarehouseID: w1, SKUCode: "REV-1", AfterCost: 12, Reason: "供应商调价",
	})
	if err != nil {
		t.Fatalf("重估失败: %v", err)
	}
	// 库存行成本更新
	var cost float64
	if err := db.Raw(`SELECT cost_price FROM inventory_stocks WHERE project_id = ? AND sku_code = 'REV-1'`, pid).Scan(&cost).Error; err != nil {
		t.Fatal(err)
	}
	if cost != 12 {
		t.Fatalf("重估后库存行成本应为 12，实际 %v", cost)
	}
	// 历史流水成本不变
	var histCost float64
	if err := db.Raw(`SELECT unit_cost FROM inventory_stock_movements WHERE id = ?`, mvID).Scan(&histCost).Error; err != nil {
		t.Fatal(err)
	}
	if histCost != 5 {
		t.Fatalf("历史流水单位成本应保持 5，实际 %v", histCost)
	}
	// 重估单不可改删
	if err := db.Exec(`UPDATE inventory_cost_revaluations SET after_cost = 99 WHERE id = ?`, revalID).Error; err == nil {
		t.Fatalf("重估单 UPDATE 应被拒绝")
	}
	if err := db.Exec(`DELETE FROM inventory_cost_revaluations WHERE id = ?`, revalID).Error; err == nil {
		t.Fatalf("重估单 DELETE 应被拒绝")
	}
}

// 每日汇总幂等：清空后由流水重建结果一致。
func TestDailyOutRebuildIsIdempotent(t *testing.T) {
	svc, db, pid := newFixture(t)
	if db == nil {
		return
	}
	w1 := seedWarehouse(t, db, pid, "WH1", true, 1)
	seedStock(t, db, pid, w1, "D-1", 100, 0)
	day := time.Now().UTC().AddDate(0, 0, -1)
	mid := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		if err := db.Exec(`INSERT INTO inventory_stock_movements
			(id, project_id, warehouse_id, sku_code, direction, reason_code, quantity, delta, quantity_before, quantity_after, batch_id, create_time)
			VALUES (gen_random_uuid(), ?, ?, 'D-1', 'out', 'manual_out', 1, -1, 5, 4, gen_random_uuid(), ?)`,
			pid, w1, mid).Error; err != nil {
			t.Fatalf("造流水: %v", err)
		}
	}
	if err := svc.RebuildDailyOut(context.Background(), pid, day); err != nil {
		t.Fatalf("首次重建: %v", err)
	}
	if err := svc.RebuildDailyOut(context.Background(), pid, day); err != nil {
		t.Fatalf("重复重建: %v", err)
	}
	var n int
	if err := db.Raw(`SELECT COALESCE(SUM(out_quantity),0) FROM inventory_sku_daily_out WHERE project_id = ? AND sku_code = 'D-1'`, pid).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("幂等重建后出库合计应为 3，实际 %d", n)
	}
	if err := db.Exec(`DELETE FROM inventory_sku_daily_out WHERE project_id = ?`, pid).Error; err != nil {
		t.Fatalf("清空派生表: %v", err)
	}
	if err := svc.RebuildDailyOut(context.Background(), pid, day); err != nil {
		t.Fatalf("清空后重建: %v", err)
	}
	var n2 int
	if err := db.Raw(`SELECT COALESCE(SUM(out_quantity),0) FROM inventory_sku_daily_out WHERE project_id = ? AND sku_code = 'D-1'`, pid).Scan(&n2).Error; err != nil {
		t.Fatal(err)
	}
	if n2 != 3 {
		t.Fatalf("清空重建结果应与原一致（3），实际 %d", n2)
	}
}

func TestLegacyMixedCaseSKUIsOneStock(t *testing.T) {
	svc, db, pid := newFixture(t)
	wh := seedWarehouse(t, db, pid, "WH1", true, 1)
	seedStock(t, db, pid, wh, "mix-A", 10, 1)
	ctx := t.Context()
	ref := inventorycontract.Ref{ProjectID: pid, RefID: "sku-ref"}
	if _, err := svc.Reserve(ctx, ref, []inventorycontract.SKULine{{SKUCode: "Mix-a", Quantity: 3}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeductStock(ctx, &inventorydto.DeductStockReq{ProjectID: pid, ReasonCode: "sale_out", SourceType: "outbound_order", SourceRef: "unreserved", Lines: []inventorydto.StockChangeLineReq{{SKUCode: "MIX-A", WarehouseID: wh, Quantity: 6}}}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := svc.Release(ctx, ref); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.AvailableBySKU(ctx, pid, []string{"mix-a"})
	if err != nil || len(got) != 1 || got[0].Available != 3 || got[0].OnHand != 4 || got[0].Reserved != 1 {
		t.Fatalf("可售与库存不一致 %+v %v", got, err)
	}
	var count int64
	if err := db.Table("inventory_stocks").Where("warehouse_id = ?", wh).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("出现影子行 %d %v", count, err)
	}
}
