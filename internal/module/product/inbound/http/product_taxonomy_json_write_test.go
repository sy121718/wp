package producthttp

import (
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

const taxonomyTestButtonsKey = "taxonomy_test_buttons"

func taxonomyJSONWriteRequest(t *testing.T, h *ProductHandle, route, target string, mw web.Middleware) *httptest.ResponseRecorder {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	if mw != nil {
		engine.Use(mw)
	}
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(c *web.Ctx, path, method string) bool {
			raw, ok := c.Get(taxonomyTestButtonsKey)
			if !ok {
				return false
			}
			btns, _ := raw.(map[string]bool)
			switch method + " " + path {
			case "POST /api/product/category/create", "GET /admin/product-categories/new":
				return btns["product.category_create"]
			case "POST /api/product/category/update":
				return btns["product.category_update"]
			case "POST /api/product/category/delete":
				return btns["product.category_delete"]
			case "POST /api/product/category/bulk-delete":
				return btns["product.category_delete"]
			case "POST /api/product/brand/create", "GET /admin/product-brands/new":
				return btns["product.brand_create"]
			case "POST /api/product/brand/update":
				return btns["product.brand_update"]
			case "POST /api/product/brand/delete":
				return btns["product.brand_delete"]
			case "POST /api/product/brand/bulk-delete":
				return btns["product.brand_delete"]
			case "POST /api/product/tag/create", "GET /admin/product-tags/new":
				return btns["product.tag_create"]
			case "POST /api/product/tag/update":
				return btns["product.tag_update"]
			case "POST /api/product/tag/delete":
				return btns["product.tag_delete"]
			case "POST /api/product/tag/bulk-delete":
				return btns["product.tag_delete"]
			case "POST /api/product/tag/recalc":
				return btns["product.tag_recalc"]
			}
			return false
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	switch route {
	case "/admin/product-categories":
		engine.Group("").Scene("product").GET(route, h.ProductCategoriesPage)
		if err := engine.Group(route).BindViews(); err != nil {
			t.Fatal(err)
		}
	case "/admin/product-brands":
		engine.Group("").Scene("product").GET(route, h.ProductBrandsPage)
		if err := engine.Group(route).BindViews(); err != nil {
			t.Fatal(err)
		}
	case "/admin/product-tags":
		engine.Group("").Scene("product").GET(route, h.ProductTagsPage)
		if err := engine.Group(route).BindViews(); err != nil {
			t.Fatal(err)
		}
	case "/admin/product-brands/edit":
		engine.Group("").Scene("product").Page().GET(route, h.ProductBrandEditPage)
	case "/admin/product-categories/edit":
		engine.Group("").Scene("product").Page().GET(route, h.ProductCategoryEditPage)
	case "/admin/product-tags/edit":
		engine.Group("").Scene("product").Page().GET(route, h.ProductTagEditPage)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func taxonomyAllButtons() web.Middleware {
	return func(c *web.Ctx) {
		c.Set(taxonomyTestButtonsKey, map[string]bool{
			"product.category_create": true, "product.category_update": true, "product.category_delete": true,
			"product.brand_create": true, "product.brand_update": true, "product.brand_delete": true,
			"product.tag_create": true, "product.tag_update": true, "product.tag_delete": true, "product.tag_recalc": true,
		})
	}
}

func assertContainsAll(t *testing.T, html string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Errorf("页面缺少 %q（写入口会退化成原生提交或干脆没有）", want)
		}
	}
}

func assertContainsNone(t *testing.T, html string, gones []string) {
	t.Helper()
	for _, gone := range gones {
		if strings.Contains(html, gone) {
			t.Errorf("页面仍残留 %q：页面 POST 与 JSON 写端点并存，谁接管提交取决于属性顺序", gone)
		}
	}
}

func TestCategoryPageUsesNativeHTMLWrites(t *testing.T) {
	h := taxonomyHandle(&productPageReaderStub{categories: []*productdto.CategoryResp{{ID: "c1", ProjectID: "p1", Name: "男装"}}})
	rec := taxonomyJSONWriteRequest(t, h, "/admin/product-categories", "/admin/product-categories?project=p1", taxonomyAllButtons())
	if rec.Code != http.StatusOK {
		t.Fatalf("整页 GET 状态码 = %d, want 200", rec.Code)
	}
	html := rec.Body.String()
	assertContainsAll(t, html, []string{
		"data-list-bulk",
		`method="post" action="/api/product/category/bulk-delete"`,
		`data-write-reload`,
		`method="post" action="/api/product/category/delete"`,
		"data-write-status",
		"data-write-host",
	})
	form, err := os.ReadFile("../../../../templates/admin/product/drawers/product_category_form.html")
	if err != nil {
		t.Fatalf("读分类表单失败: %v", err)
	}
	assertContainsAll(t, string(form), []string{
		`data-write-builder="product-category"`,
		`action='{{safeURL(create ? "/api/product/category/create" : "/api/product/category/update")}}'`,
		"data-write-status",
	})
	assertContainsNone(t, html, []string{
		`action="/admin/product-categories/bulk-delete"`,
		`action="/admin/product-categories/delete"`,
		`action="/admin/product-categories/create"`,
	})
}

func TestBrandPageUsesNativeHTMLWrites(t *testing.T) {
	h := taxonomyHandle(&productPageReaderStub{brands: []*productdto.BrandResp{{ID: "b1", Name: "品牌一"}}})
	rec := taxonomyJSONWriteRequest(t, h, "/admin/product-brands", "/admin/product-brands?project=p1", taxonomyAllButtons())
	if rec.Code != http.StatusOK {
		t.Fatalf("整页 GET 状态码 = %d, want 200", rec.Code)
	}
	html := rec.Body.String()
	assertContainsAll(t, html, []string{
		"data-list-bulk",
		`method="post" action="/api/product/brand/bulk-delete"`,
		`method="post" action="/api/product/brand/delete"`,
		`data-write-reload`,
		"data-write-status",
		"data-write-host",
	})
	newForm, err := os.ReadFile("../../../../templates/admin/product/product_brand_new.html")
	if err != nil {
		t.Fatalf("读品牌新建页失败: %v", err)
	}
	editForm, err := os.ReadFile("../../../../templates/admin/product/product_brand_edit.html")
	if err != nil {
		t.Fatalf("读品牌编辑页失败: %v", err)
	}
	assertContainsAll(t, string(newForm), []string{`<form x-write`, `action="/api/product/brand/create"`})
	assertContainsAll(t, string(editForm), []string{`<form x-write`, `action="/api/product/brand/update"`})
	assertContainsNone(t, html, []string{
		`action="/admin/product-brands/bulk-delete"`,
		`action="/admin/product-brands/delete"`,
		`action="/admin/product-brands/create"`,
		`action="/admin/product-brands/update"`,
	})
}

func TestTagPageUsesNativeHTMLWrites(t *testing.T) {
	h := taxonomyHandle(&productPageReaderStub{tags: []*productdto.TagResp{{ID: "t2", Name: "自动标签", Kind: productenums.TagKindRule, CanRecalc: true, RuleType: productenums.TagRuleNewArrival, RuleValues: productdto.RuleValuesResp{Days: 30, HasDays: true}}}})
	rec := taxonomyJSONWriteRequest(t, h, "/admin/product-tags", "/admin/product-tags?project=p1", taxonomyAllButtons())
	if rec.Code != http.StatusOK {
		t.Fatalf("整页 GET 状态码 = %d, want 200", rec.Code)
	}
	html := rec.Body.String()
	assertContainsAll(t, html, []string{
		"data-list-bulk",
		`method="post" action="/api/product/tag/bulk-delete"`,
		`method="post" action="/api/product/tag/delete"`,
		`data-write-reload`,
		`method="post" action="/api/product/tag/recalc"`,
		`id="tag-recalc-all"`,
		`id="tag-recalc-t2"`,
		"data-write-status",
	})
	form, err := os.ReadFile("../../../../templates/admin/product/drawers/product_tag_form.html")
	if err != nil {
		t.Fatalf("读标签表单失败: %v", err)
	}
	assertContainsAll(t, string(form), []string{
		`data-write-builder="product-tag"`,
		`action='{{safeURL(create ? "/api/product/tag/create" : "/api/product/tag/update")}}'`,
	})
	assertContainsNone(t, html, []string{
		`action="/admin/product-tags/bulk-delete"`,
		`action="/admin/product-tags/delete"`,
		`action="/admin/product-tags/recalc"`,
		`action="/admin/product-tags/create"`,
		`action="/admin/product-tags/update"`,
	})
}
