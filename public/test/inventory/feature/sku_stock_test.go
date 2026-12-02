package feature

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventoryservice "go_wp/internal/module/inventory/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/public/schema"
	"go_wp/public/test/support"
)

func newFixture(t *testing.T) (*inventoryservice.Service, *gorm.DB, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		return nil, nil, ""
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema: %v", err)
	}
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
	// 应先吃 w1 的 3，再从 w2 取 5。
	if len(res) != 2 || res[0].WarehouseID != w1 || res[0].Quantity != 3 || res[1].Quantity != 5 {
		t.Fatalf("跨仓预占分布不符：%+v", res)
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
	for _, code := range []string{"OUT", "LOW", "QUIET"} {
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
