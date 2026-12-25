package templates

import (
	productdto "go_wp/internal/module/product/dto"
	"strings"
	"testing"
)

func TestProductWarehouseFactsRenderWithoutDisplayFields(t *testing.T) {
	data := productCatalogData(map[string]any{
		"WarehouseOptions": []productdto.WarehouseOptionResp{{ID: "w1", Name: "仓<一>", Code: "SZ", IsDefault: true}},
		"SKUCatalog":       []*productdto.SKUCatalogEntryResp{{SKUCode: "SKU-1", Name: "SKU<一>", SpecValue: "规格&1", Available: 12}},
	})
	for _, name := range []string{"products", "products_new", "product_edit"} {
		out, err := render(t, groupDSet(t), "admin/product/"+name, data, groupDRenderScope())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// 编辑页的合成抽屉展示 SKU 目录，只有列表页展示仓库选项。
		wants := []string{"</html>"}
		if name == "product_edit" {
			wants = append(wants, "SKU-1", "SKU&lt;一&gt;", "规格&amp;1")
		} else if name == "products" {
			wants = append(wants, `data-wb-hover="pin"`, "仓&lt;一&gt;", `<span class="peek-sub text-mono">SZ</span>`)
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s 缺少格式化后的字段 %q", name, want)
			}
		}
		if strings.Contains(out, "仓<一>") {
			t.Errorf("%s 仓库名称未转义", name)
		}
	}
}
