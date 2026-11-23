package feature

import (
	"context"
	"strings"
	"testing"

	inventorydto "go_wp/internal/module/inventory/dto"
)

func TestInventoryOverviewSummarizesWarehousesAndDrillsIntoFilteredSKUs(t *testing.T) {
	engine, f := newInventoryPageEngine(t)
	if engine == nil {
		return
	}
	ctx := context.Background()

	sz := f.createWarehouse(t, "SZ", "苏州仓", true)
	sh := f.createWarehouse(t, "SH", "上海仓", false)

	for _, row := range []inventorydto.CreateStockReq{
		{ProjectID: f.projectID, WarehouseID: sz.ID, SKUCode: "SHARED-1", Name: "共用商品", Quantity: 5, TrackQuantity: true},
		{ProjectID: f.projectID, WarehouseID: sz.ID, SKUCode: "SZ-2", Name: "苏州商品", Quantity: 7, TrackQuantity: true},
		{ProjectID: f.projectID, WarehouseID: sz.ID, SKUCode: "FREE-1", Name: "不限量货", TrackQuantity: false},
		{ProjectID: f.projectID, WarehouseID: sh.ID, SKUCode: "SHARED-1", Name: "共用商品", Quantity: 3, TrackQuantity: true},
		{ProjectID: f.projectID, WarehouseID: sh.ID, SKUCode: "SH-3", Name: "上海商品", Quantity: 9, TrackQuantity: true},
	} {
		req := row
		if _, err := f.inventory.CreateStock(ctx, &req); err != nil {
			t.Fatalf("建货行 %s 失败: %v", req.SKUCode, err)
		}
	}

	summaries, err := f.inventory.ListWarehouseStockSummaries(ctx,
		&inventorydto.WarehouseStockSummaryReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("读仓库库存汇总失败: %v", err)
	}
	byWarehouse := make(map[string]*inventorydto.WarehouseStockSummaryResp, len(summaries))
	for _, s := range summaries {
		byWarehouse[s.WarehouseID] = s
	}
	szSummary := byWarehouse[sz.ID]
	if szSummary == nil {
		t.Fatalf("苏州仓没有汇总行：%+v", summaries)
	}
	if szSummary.SKUCount != 3 || szSummary.Quantity != 12 || szSummary.UnlimitedCount != 1 {
		t.Fatalf("苏州仓汇总应为 SKU=3、总数量=12、不限量=1，实际 %+v", *szSummary)
	}
	shSummary := byWarehouse[sh.ID]
	if shSummary == nil {
		t.Fatalf("上海仓没有汇总行：%+v", summaries)
	}
	if shSummary.SKUCount != 2 || shSummary.Quantity != 12 || shSummary.UnlimitedCount != 0 {
		t.Fatalf("上海仓汇总应为 SKU=2、总数量=12、不限量=0，实际 %+v", *shSummary)
	}

	rec := httptestGet(engine, "/admin/inventory?project="+f.projectID)
	if rec.Code != 200 {
		t.Fatalf("库存概览应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	page := rec.Body.String()
	for _, want := range []string{
		"库存概览", "苏州仓", "上海仓", "默认仓",
		"总数量", "SKU 数", "可售", "不限量",
		`href="/admin/inventory/skus?project=` + f.projectID + "&amp;warehouseId=" + sz.ID + `"`,
		`href="/admin/inventory/skus?project=` + f.projectID + "&amp;warehouseId=" + sh.ID + `"`,
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("库存概览缺少 %q", want)
		}
	}
	if !strings.Contains(page, `data-label="总数量"`) || !strings.Contains(page, `<td data-label="总数量">`) {
		t.Fatalf("苏州仓行应显示总数量列：%s", page)
	}

	drill := httptestGet(engine, "/admin/inventory/skus?project="+f.projectID+"&warehouseId="+sz.ID)
	if drill.Code != 200 {
		t.Fatalf("从概览进入仓内 SKU 列表应 200，实际 %d：%s", drill.Code, drill.Body.String())
	}
	skuPage := drill.Body.String()
	for _, want := range []string{"共用商品", "苏州商品", "不限量货", "苏州仓"} {
		if !strings.Contains(skuPage, want) {
			t.Fatalf("仓内 SKU 列表缺少 %q", want)
		}
	}
	if strings.Contains(skuPage, "上海商品") {
		t.Fatalf("仓内 SKU 列表应只显示苏州仓的行：%s", skuPage)
	}
}
