package producthttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func attributesPageRequest(t *testing.T, h *ProductHandle, target string) *httptest.ResponseRecorder {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			switch method + " " + path {
			case "POST /api/product/attribute/create", "POST /api/product/attribute/update",
				"POST /api/product/attribute/delete", "POST /api/product/attribute/bulk-delete",
				"GET /admin/product-attributes/new":
				return true
			}
			return false
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Set("button_set", map[string]bool{
			"product.attribute_create": true,
			"product.attribute_update": true,
			"product.attribute_delete": true,
		})
		c.Next()
	})
	admin := engine.Group("/admin").Scene("product")
	admin.GET("/product-attributes", h.ProductAttributesPage).Name("admin.product.attributes")
	if err := engine.Group("/admin/product-attributes").BindViews(); err != nil {
		t.Fatal(err)
	}
	registerNamedStubs(engine, "/admin", map[string]string{
		"admin.product.attributesNew":  "/product-attributes/new",
		"admin.product.attributesEdit": "/product-attributes/edit",
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestProductAttributesPageSuccessRendersRows(t *testing.T) {
	stub := &productPageReaderStub{attributes: []*productdto.AttributeResp{{ID: "a1", ProjectID: "p1", Key: "color", Name: "颜色", IsVariation: true, Values: []productdto.AttributeValueResp{{ID: "v1", Label: "红色", Sort: 3, Enabled: true}}}}}
	rec := attributesPageRequest(t, &ProductHandle{svc: stub}, "/admin/product-attributes?project=p1&keyword=col&variation=1&page=2")
	if rec.Code != 200 {
		t.Fatalf("渲染失败: %d %s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"</html>", "颜色", "/admin/product-attributes/edit", "/admin/product-attributes/new", "/api/product/attribute/delete"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("缺少%s", want)
		}
	}
	if len(stub.queryReqs) != 1 || stub.queryReqs[0].Keyword != "col" || stub.queryReqs[0].Page != 2 || stub.queryReqs[0].Variation != "1" {
		t.Fatalf("查询参数丢失: %+v", stub.queryReqs)
	}
}
func TestProductAttributesPageUnknownProjectIsBadRequest(t *testing.T) {
	productPageErrWords(t)
	stub := &productPageReaderStub{}
	rec := attributesPageRequest(t, &ProductHandle{svc: stub}, "/admin/product-attributes?project=missing")
	assertProductHTMLFailure(t, "工程不存在", rec, http.StatusBadRequest)
	if len(stub.queryReqs) != 0 {
		t.Fatal("无效工程之后仍查属性")
	}
}
func TestProductAttributeWriteEndpointsLiveOnOwnPages(t *testing.T) {
	stub := &productPageReaderStub{attributes: []*productdto.AttributeResp{{ID: "a1", Name: "颜色"}}}
	rec := attributesPageRequest(t, &ProductHandle{svc: stub}, "/admin/product-attributes?project=p1")
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	for _, action := range []string{"delete", "bulk-delete"} {
		if !strings.Contains(rec.Body.String(), "/api/product/attribute/"+action) {
			t.Errorf("列表页缺少%s", action)
		}
	}
	if strings.Contains(rec.Body.String(), "/admin/product-attributes/value-rows") {
		t.Fatal("行编辑仍回传服务端")
	}
	forms, err := os.ReadFile("../../../../templates/admin/product/drawers/product_attribute_form.html")
	if err != nil {
		t.Fatalf("读属性组表单失败: %v", err)
	}
	values, err := os.ReadFile("../../../../templates/admin/product/components/product_attribute_values_form.html")
	if err != nil {
		t.Fatalf("读属性值表单失败: %v", err)
	}
	if !strings.Contains(string(forms), `action='{{safeURL(create ? "/api/product/attribute/create" : "/api/product/attribute/update")}}'`) {
		t.Error("属性组表单缺少新建 / 更新端点")
	}
	if !strings.Contains(string(values), "/api/product/attribute/set-values") {
		t.Error("属性值表单缺少 /api/product/attribute/set-values")
	}
}
