package feature

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
)

func countSQLQueries(t *testing.T, db *gorm.DB, fn func()) int64 {
	t.Helper()
	var n atomic.Int64
	name := fmt.Sprintf("t66:count:%s", t.Name())
	if err := db.Callback().Query().Before("gorm:query").Register(name, func(_ *gorm.DB) {
		n.Add(1)
	}); err != nil {
		t.Fatalf("注册 GORM 查询计数回调失败: %v", err)
	}
	defer func() {
		_ = db.Callback().Query().Remove(name)
	}()
	fn()
	return n.Load()
}

func TestListWarehouseSKUsByProjectIsO1SQL(t *testing.T) {
	svc, db, pid := newFixture(t)
	if svc == nil {
		return
	}
	ctx := context.Background()

	const warehouses = 10
	for i := 0; i < warehouses; i++ {
		code := fmt.Sprintf("WH%02d", i)
		whID := seedWarehouse(t, db, pid, code, true, i)
		sku := fmt.Sprintf("%s-SKU-01", code)
		if _, err := svc.CreateSKU(ctx, &inventorydto.CreateSKUReq{
			ProjectID: pid,
			SKUCode:   sku,
			Name:      "SKU " + code,
		}); err != nil {
			t.Fatalf("创建 SKU 主档失败: %v", err)
		}
		seedStock(t, db, pid, whID, sku, 10, 0)
	}

	var groupedLen int
	sqlCount := countSQLQueries(t, db, func() {
		grouped, err := svc.ListWarehouseSKUsByProject(ctx, pid, 50)
		if err != nil {
			t.Fatalf("ListWarehouseSKUsByProject 失败: %v", err)
		}
		groupedLen = len(grouped)
	})
	if groupedLen != warehouses {
		t.Fatalf("应返回 %d 个仓库分组，实际 %d", warehouses, groupedLen)
	}
	if sqlCount > 3 {
		t.Fatalf("10 个仓库应走 O(1) 常量 SQL 查齐，实际 SELECT 次数=%d（疑似存在 N+1）", sqlCount)
	}
}
