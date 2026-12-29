package templates

import (
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
)

func TestProductCreateFormSharedScanAndOptionalInputs(t *testing.T) {
	data := productCatalogData(map[string]any{
		"WarehouseSKUOptions": []productdto.WarehouseSKUGroupResp{
			{WarehouseName: "甲仓", WarehouseCode: "A", Items: []productdto.WarehouseSKUItemResp{{SKUCode: "Abc"}}},
			{WarehouseName: "乙仓", WarehouseCode: "B", Items: []productdto.WarehouseSKUItemResp{{SKUCode: "B-123"}}},
		},
	})
	out, err := render(t, groupDSet(t), "admin/product/products_new.html", data, groupDRenderScope())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`list="create-sku-candidates"`, `value="Abc"`, `value="B-123"`, `data-show-if-key="setDefaultPrice"`, `data-show-if-field="setDefaultPrice"`, `data-show-if-value="1"`, `name="defaultPrice"`} {
		if !strings.Contains(out, want) {
			t.Errorf("建表单缺少 %s", want)
		}
	}
	for _, gone := range []string{"product-create-form.js", `name="setDefaultPrice"`, `data-warehouse-check`} {
		if strings.Contains(out, gone) {
			t.Errorf("建表单含多余入口或提交字段 %s", gone)
		}
	}
}
