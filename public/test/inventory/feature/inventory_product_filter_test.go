package feature

import (
	"context"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
)

// 仓库 SKU 列表按 productId 筛：只返回该商品的库存行。
func TestWarehouseSKUListFiltersByProduct(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p1 := mustProductPriced(t, f, "库存筛选商品甲", 9.9)
	p2 := mustProductPriced(t, f, "库存筛选商品乙", 19.9)
	v1 := f.firstVariant(t, p1.ID)
	v2 := f.firstVariant(t, p2.ID)
	mustBindExternalSKU(t, f, wh.ID, v1.ID, "EXT-FLT-1")
	mustBindExternalSKU(t, f, wh.ID, v2.ID, "EXT-FLT-2")

	rows, err := f.inventory.ListWarehouseSKUs(ctx, &inventorydto.ListWarehouseSKUReq{
		ProjectID: f.projectID, WarehouseID: wh.ID, ProductID: p1.ID, Size: 50,
	})
	if err != nil {
		t.Fatalf("按商品列仓库 SKU 失败: %v", err)
	}
	if len(rows) != 1 || rows[0].ProductID != p1.ID {
		t.Fatalf("按商品应只命中 1 行商品甲的库存，实际 %d 行", len(rows))
	}
	all, err := f.inventory.ListWarehouseSKUs(ctx, &inventorydto.ListWarehouseSKUReq{
		ProjectID: f.projectID, WarehouseID: wh.ID, Size: 50,
	})
	if err != nil {
		t.Fatalf("列仓库 SKU 失败: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("不带 productId 应返回 2 行，实际 %d", len(all))
	}
}
