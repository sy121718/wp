package inventoryservice_test

import (
	"context"
	"strings"
	"testing"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	"go_wp/pkg/database/txctx"
)

// 即使测试库的连接角色可绕过 RLS，也要在第一笔 SKU 写入前检查工程绑定。
func TestCreateStockUsesProjectTransaction(t *testing.T) {
	db, svc, pid, wh := setupBatchServicePG(t)
	var connection gorm.ConnPool
	writes := map[string]int{"inventory_skus": 0, "inventory_stocks": 0, "inventory_stock_movements": 0}
	err := db.Callback().Create().Before("gorm:create").Register("test:check_stock_project", func(tx *gorm.DB) {
		table := tx.Statement.Table
		if _, tracked := writes[table]; !tracked {
			return
		}
		writes[table]++
		active, scope, ok := txctx.Active(tx.Statement.Context)
		if !ok || scope != pid || active.Statement.ConnPool != tx.Statement.ConnPool {
			t.Errorf("%s 未使用当前工程事务，期望 %s，实际 %s", table, pid, scope)
		}
		if connection == nil {
			connection = tx.Statement.ConnPool
		} else if connection != tx.Statement.ConnPool {
			t.Errorf("%s 没有与主档使用同一事务", table)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const code = "SCOPE-01"
	stock := seedStockRowPG(t, svc, pid, wh, code, 50, 12)
	for table, n := range writes {
		if n != 1 {
			t.Errorf("%s 写入 %d 次，期望一次", table, n)
		}
	}
	sku, err := svc.GetSKU(ctx, pid, code)
	if err != nil || sku == nil || sku.Name != "测试货品 "+code || sku.Status != "active" {
		t.Fatalf("主档回读失败，%+v，%v", sku, err)
	}
	rows, err := svc.ListStocksBySKU(ctx, &inventorydto.ListStockBySKUReq{ProjectID: pid, SKUCode: code})
	if err != nil || len(rows) != 1 || rows[0].ID != stock.ID || rows[0].AvailableQuantity != 50 {
		t.Fatalf("库存回读失败，%+v，%v", rows, err)
	}
	moves, err := svc.ListMovements(ctx, &inventorydto.ListMovementReq{ProjectID: pid, SKUCode: code})
	if err != nil || len(moves) != 1 || moves[0].StockID != stock.ID || moves[0].Delta != 50 || moves[0].OperatorID != "op-1" {
		t.Fatalf("初始入库流水回读失败，%+v，%v", moves, err)
	}
}

// 商品详情和上架分别使用可售量与主档启用状态，不能只核对仓库页的库存行。
func TestCreatedStockAvailabilityUsesProjectScope(t *testing.T) {
	db, svc, pid, wh := setupBatchServicePG(t)
	const code = "STOCK-01"
	seedStockRowPG(t, svc, pid, wh, code, 50, 12)
	ctx := context.Background()
	active, err := svc.ActiveSKUCodes(ctx, pid, []string{code})
	if err != nil || !active[code] {
		t.Fatalf("上架校验找不到启用的 SKU，%v，%v", active, err)
	}

	var checked bool
	err = db.Callback().Row().Before("gorm:row").Register("test:check_stock_read_scope", func(tx *gorm.DB) {
		// 只检查库存行的查询，避免用已带工程作用域的仓库列表误判。
		if tx.Statement.Table != "inventory_stocks" && (tx.Statement.TableExpr == nil ||
			!strings.Contains(tx.Statement.TableExpr.SQL, "inventory_stocks")) {
			return
		}
		checked = true
		activeTx, scope, ok := txctx.Active(tx.Statement.Context)
		if !ok || scope != pid || activeTx.Statement.ConnPool != tx.Statement.ConnPool {
			t.Errorf("查询可售库存时工程事务丢失，期望 %s，实际 %s", pid, scope)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := svc.AvailableBySKU(ctx, pid, []string{code})
	if err != nil || !checked || len(rows) != 1 || rows[0].SKUCode != code || !rows[0].Known ||
		rows[0].Available != 50 || len(rows[0].ByWarehouse) != 1 || rows[0].ByWarehouse[0].WarehouseID != wh {
		t.Fatalf("可售库存未读取正确的仓库和数量，查询=%v，结果=%+v，错误=%v", checked, rows, err)
	}
}
