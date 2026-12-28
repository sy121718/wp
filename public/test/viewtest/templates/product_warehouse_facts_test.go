package templates

import (
	"fmt"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
)

func TestProductWarehouseFactsRenderWithoutDisplayFields(t *testing.T) {
	data := productCatalogData(map[string]any{
		"ProjectID": "pr1", "ProductID": "p1",
		"WarehouseOptions": []productdto.WarehouseOptionResp{{ID: "w1", Name: "仓<一>", Code: "SZ", IsDefault: true}},
		"SKUCatalog":       []*productdto.SKUCatalogEntryResp{{SKUCode: "SKU-1", Name: "SKU<一>", SpecValue: "规格&1", Available: 12}},
	})
	for _, name := range []string{"products", "products_new", "product_edit", "drawers/variant_import"} {
		out, err := render(t, groupDSet(t), "admin/product/"+name, data, groupDRenderScope())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// 仓库 SKU 目录仅在打开导入抽屉时加载。
		wants := []string{"</html>"}
		if name == "product_edit" && strings.Contains(out, "SKU-1") {
			t.Fatal("编辑页提前输出仓库目录")
		}
		if name == "drawers/variant_import" {
			wants = []string{"SKU-1", "SKU&lt;一&gt;", "规格&amp;1"}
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

func TestProductEditVariantCatalogDoesNotMultiply(t *testing.T) {
	p := groupDProductRow()
	for i := 1; i < 48; i++ {
		v := *p.Variants[0]
		v.ID = fmt.Sprintf("variant-%d", i)
		p.Variants = append(p.Variants, &v)
	}
	data := productCatalogData(map[string]any{"Product": p})
	set := groupDSet(t)
	page := func() string {
		body, err := render(t, set, "admin/product/product_edit", data, groupDRenderScope())
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	before := page()
	entries := make([]*productdto.SKUCatalogEntryResp, 256)
	for i := range entries {
		entries[i] = &productdto.SKUCatalogEntryResp{SKUCode: fmt.Sprintf("warehouse-only-%d", i)}
	}
	data["SKUCatalog"] = entries
	out := page()
	if strings.Contains(out, "warehouse-only-") || strings.Contains(out, "variant-bind-form-") || strings.Contains(out, "variant-edit-form-") || strings.Contains(out, "variant-synth-form") || len(out) != len(before) {
		t.Fatalf("编辑页不能预装目录及重复抽屉，目录为空时 %d 字节，增加 256 项后 %d 字节", len(before), len(out))
	}
	for _, name := range []string{"edit", "bind"} {
		prefix := `data-drawer-src="/admin/products/variants/` + name + "?"
		if got := strings.Count(out, prefix); got != len(p.Variants) {
			t.Fatalf("%s 抽屉触发器数量 %d", name, got)
		}
		if !strings.Contains(out, prefix+"project=pr1&amp;product=p1&amp;id=variant-47") {
			t.Errorf("%s 抽屉缺少完整查询参数", name)
		}
	}
	if !strings.Contains(out, `data-drawer-src="/admin/products/variants/import?project=pr1&amp;product=p1"`) {
		t.Fatal("目录导入触发器缺少工程或商品")
	}
	for _, want := range []string{`data-drawer-title="从仓库 SKU 导入"`, `>从仓库 SKU 导入</button>`, `>编辑</button>`, `>绑定 SKU</button>`} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少抽屉标题或按钮文案 %q", want)
		}
	}
	t.Logf("48 个变体，目录从 0 增至 256 项，首屏保持 %d 字节", len(out))
}

func TestProductEditVariantPermissionMatrix(t *testing.T) {
	set := groupDSet(t)
	for _, tc := range []struct {
		name                string
		read, preview, save bool
	}{
		{"仅旧生成权限", false, false, false},
		{"仅预览", false, true, false},
		{"仅保存", false, false, true},
		{"读取", true, false, false},
		{"预览和保存", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := productCatalogData(map[string]any{
				"Scope": map[string]any{"ProjectID": "pr1", "PricingEnabled": true, "BundleEnabled": true},
				"canAccess": func(path string, method ...string) bool {
					switch method[0] + " " + path {
					case "GET /api/product/get":
						return tc.read
					case "POST /api/product/variant/preview":
						return tc.preview
					case "POST /api/product/variant/save":
						return tc.save
					case "POST /api/product/variant/generate", "POST /api/product/update":
						return true
					}
					return false
				}})
			body, err := render(t, set, "admin/product/product_edit", data, groupDRenderScope())
			if err != nil {
				t.Fatal(err)
			}
			gen := tc.preview && tc.save
			for key, want := range map[string]bool{
				"data-generate-selected":                          gen,
				"data-variant-gen-dialog":                         gen,
				"data-variant-row-tpl":                            gen,
				`data-preview-url="/api/product/variant/preview"`: gen,
				`action="/api/product/variant/save"`:              tc.save,
				`href="/admin/products/rating?`:                   tc.read,
				`data-read-src="/admin/products/purchase-rules?`:  tc.read,
				`href="/admin/translations/edit?`:                 false,
				`href="/admin/product-attributes/edit?`:           false,
				`href="/admin/products?project=`:                  false,
			} {
				if strings.Contains(body, key) != want {
					t.Errorf("%q 应展示=%t", key, want)
				}
			}
		})
	}
}
