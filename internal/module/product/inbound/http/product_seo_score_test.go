package producthttp

import (
	json "go_wp/pkg/jsonx"
	"os"
	"strings"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
)

// TestProductSEOIndependentPermissions 验证评分权限独立于编辑权限：
// 商品入口在详情页，分类 / 品牌的评分区在各自编辑页。
func TestProductSEOIndependentPermissions(t *testing.T) {
	for _, kind := range []string{"product", "category", "brand"} {
		permission, path := "product:seo_score", "/api/product/seo-score"
		if kind != "product" {
			permission = "product:" + kind + "_seo_score"
			path = "/api/product/" + kind + "/seo-score"
		}
		for _, tc := range []struct {
			name         string
			perms        map[string]bool
			update, want bool
		}{
			{"缺失", nil, true, false},
			{"显式拒绝", map[string]bool{permission: false}, true, false},
			{"其他评分权限", map[string]bool{"product:seo_score": kind != "product", "product:category_seo_score": kind != "category", "product:brand_seo_score": kind != "brand"}, true, false},
			{"仅评分权限", map[string]bool{permission: true}, false, true},
			{"评分与编辑权限", map[string]bool{permission: true}, true, true},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				allowed := map[string]bool{}
				for code, allow := range tc.perms {
					if allow {
						switch code {
						case "product:seo_score":
							allowed["POST /api/product/seo-score"] = true
						case "product:category_seo_score":
							allowed["POST /api/product/category/seo-score"] = true
						case "product:brand_seo_score":
							allowed["POST /api/product/brand/seo-score"] = true
						}
					}
				}
				if tc.update {
					switch kind {
					case "product":
						allowed["POST /api/product/update"] = true
					case "category":
						allowed["POST /api/product/category/update"] = true
					case "brand":
						allowed["POST /api/product/brand/update"] = true
					}
				}
				data := productPageLayoutData(map[string]any{
					"title": "SEO 权限", "menu": "products", "Err": "",
					"Scope": &productcontract.CatalogScope{ProjectID: "proj-1"},
					"canAccess": func(path string, method ...string) bool {
						m := "GET"
						if len(method) > 0 && method[0] != "" {
							m = method[0]
						}
						return allowed[m+" "+path]
					},
				})
				template := "admin/product/product_detail.html"
				switch kind {
				case "product":
					p := productRowForRender()
					data["Product"] = p
					data["Detail"] = productservice.MatchProductDetail(p, "", "", nil)
				case "category":
					template = "admin/product/product_category_edit.html"
					data["Category"] = &productdto.CategoryResp{ID: "category1", Name: "分类"}
					data["Categories"], data["CancelHref"] = []*productdto.CategoryResp{}, "/admin/product-categories"
				case "brand":
					template = "admin/product/product_brand_edit.html"
					data["Brand"] = &productdto.BrandResp{ID: "brand1", Name: "品牌"}
					data["CancelHref"] = "/admin/product-brands"
				}
				out := renderAdminTemplate(t, template, data)
				if kind == "product" {
					// 商品评分表单在独立页，入口显示与否只认评分权限。
					if got := strings.Contains(out, `href="/admin/products/seo`); got != tc.want {
						t.Fatalf("评分入口授权不符：got=%v want=%v", got, tc.want)
					}
					return
				}
				if got := strings.Contains(out, `method="post" action="`+path+`"`); got != tc.want {
					t.Fatalf("评分表单授权不符：got=%v want=%v", got, tc.want)
				}
			})
		}
	}
}

func testTranslateFunc() func(key, fallback string) string {

	return func(key, fallback string) string {
		if fallback != "" {
			return fallback
		}
		return key
	}
}

func productRowForRender() *productdto.ProductResp {
	attr := &productdto.AttributeResp{ID: "a1", Key: "color", Name: "颜色", IsVariation: true, Values: []productdto.AttributeValueResp{}}
	return &productdto.ProductResp{
		ID: "p1", ProjectID: "p1", Name: "测试商品", Slug: "tee", Status: "published", PriceMin: 59, PriceMax: 99, VariantCount: 1,
		Variants:   []*productdto.VariantResp{{ID: "v1", SKUCode: "SZ_TEE_001", Price: 59, Enabled: true, NextEnabled: "0", StockTotal: 10, OptionValues: json.RawMessage("{}")}},
		Attributes: []*productdto.AttributeResp{attr}, Categories: []*productdto.CategoryResp{{ID: "c1", Name: "男装"}}, Rating: &productdto.RatingResp{ProjectID: "p1", ProductID: "p1"},
	}
}

func TestProductEditRendersMediaGallery(t *testing.T) {
	product := productRowForRender()
	out := renderAdminTemplate(t, "admin/product/product_edit.html", productPageLayoutData(map[string]any{
		"title": "编辑商品", "menu": "products",
		"Scope": &productcontract.CatalogScope{ProjectID: "proj-1"}, "Attributes": []*productdto.AttributeResp{}, "Categories": []*productdto.CategoryResp{}, "Brands": []*productdto.BrandResp{}, "Tags": []*productdto.TagResp{},
		"WarehouseOptions": []map[string]any{}, "Err": "",
		"HasProduct": true, "ProductID": "p1", "BackURL": "/admin/products",
		"SKUCatalog": []*productdto.SKUCatalogEntryResp{}, "BundleItems": []*productdto.BundleItemResp{}, "BundleCandidates": []*productdto.BundleCandidateResp{}, "BundleRows": []*productdto.BundleRowResp{},
		"Product":         product,
		"Statuses":        []map[string]any{{"Value": "draft", "LabelKey": "admin.products.status.draft", "LabelFallback": "草稿", "Selected": true}},
		"AttributeChecks": []map[string]any{},
		"ImagesInput":     "http://127.0.0.1:8080/storage/372.webp",
		"ImageAltsInput":  "示例 alt",
		"WeightInput":     "", "DefaultPriceInput": "",
	}))
	for _, want := range []string{
		"data-media-gallery", "data-gallery-grid", "data-gallery-addbox",
		`name="images"`, `name="imageAlts"`,
		"data-gallery-values", "data-gallery-alts",

		`name="defaultImage"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("商品编辑页的图集控件缺少 %q", want)
		}
	}
	if strings.Contains(out, `id="product-edit-images"`) {
		t.Error("图集仍是裸 textarea：应换成多图控件")
	}

	if n, box := strings.Count(out, "data-gallery-add"), strings.Count(out, "data-gallery-addbox"); n != box {
		t.Errorf("图集的添加入口应只有「＋」框一个：data-gallery-add 出现 %d 次、data-gallery-addbox 出现 %d 次", n, box)
	}
	if strings.Contains(out, "media-pair") {
		t.Error("主图与图集应各占一整行：并排后屏幕上并排两个虚线「＋」框，像同一个控件的两个格子")
	}
}

func TestTaxonomyFormsUseMediaField(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		field string
	}{
		{"分类图", "../../../../../internal/templates/admin/product/drawers/product_category_form.html", "image"},

		{"品牌 logo", "../../../../../internal/templates/admin/product/components/product_brand_form.html", "logo"},
	}
	for _, tc := range cases {
		raw, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatalf("读模板源失败：%v", err)
		}
		src := string(raw)
		for _, want := range []string{"media_field.html", "yield mediaField(", `field="` + tc.field + `"`} {
			if !strings.Contains(src, want) {
				t.Errorf("%s 的媒体字段缺少 %q", tc.name, want)
			}
		}

		if strings.Contains(src, `type="file"`) {
			t.Errorf("%s 出现了文件输入：上传与选择只该走媒体库", tc.name)
		}
	}
}
