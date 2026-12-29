package producthttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
)

func TestProductTemplateRouteRequiresProductRead(t *testing.T) {
	r := newProductPageEngine(t)
	svc := &productPageReaderStub{}
	setupProductRoutes(r.Group("/api"), r, r.Group("/admin").Page(), NewProductHandle(ProductHandleDeps{Service: svc, Reader: svc}))
	const path = "/admin/products/template"
	want := mw.AuthzTarget{Obj: "/api/product/get", Act: http.MethodGet}
	if target, ok := r.RouteMeta(http.MethodGet, path, mw.RouteAuthzMetaKey); !ok || target != want {
		t.Fatalf("详情模板路由授权目标为 %+v，期望 %+v", target, want)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?product=prod-1", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录请求应被拒绝，实际 %d %s", rec.Code, headOf(rec.Body.String()))
	}
}

func TestProductDetailTemplateUsesInjectedSiteReader(t *testing.T) {
	sites := &productSitesStub{sites: []projectcontract.SiteResp{
		{ID: "main", ProjectID: "p1", IsDefault: true}, {ID: "eu", ProjectID: "p1"},
	}}
	h := NewProductHandle(ProductHandleDeps{Service: &productPageReaderStub{}, Reader: &productservice.Service{}, Sites: sites})
	r := newProductPageEngine(t)
	r.JSON().GET("/template", h.ProductDetailTemplatePage)
	for _, tc := range []struct{ site, want string }{{"eu", "eu"}, {"other", ""}, {"", ""}} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/template?project=p1&product=prod-1&siteId="+tc.site, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"SiteID":"`+tc.want+`"`) {
			t.Fatalf("请求站点 %q，预期选择 %q，实际 %d %s", tc.site, tc.want, rec.Code, headOf(rec.Body.String()))
		}
	}
}

func TestNoWiringInProductHTTP(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读目录失败：%v", err)
	}
	seen := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		seen++
		src, rerr := os.ReadFile(filepath.Join(".", name))
		if rerr != nil {
			t.Fatalf("读 %s 失败：%v", name, rerr)
		}
		for _, forbidden := range []string{"wiring.", "func init()"} {
			if strings.Contains(string(src), forbidden) {
				t.Errorf("%s 仍含 %q：模块装配入口只留显式构造函数，容器与包级副作用归应用启动层", name, forbidden)
			}
		}
	}
	if seen == 0 {
		t.Fatal("一个生产文件都没扫到：判据失效（目录 / 后缀判定写错了）")
	}
}

func TestNoRuntimeReaderAssertionInControllers(t *testing.T) {
	const forbidden = ".(productcontract.ProductPageReader)"
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读目录失败：%v", err)
	}
	seen := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		seen++
		src, rerr := os.ReadFile(filepath.Join(".", name))
		if rerr != nil {
			t.Fatalf("读 %s 失败：%v", name, rerr)
		}
		if strings.Contains(string(src), forbidden) {
			t.Errorf("%s 里仍有读模型运行期断言（%s）：漏接会退化成运行期 500，应改 h.reader", name, forbidden)
		}
	}
	if seen == 0 {
		t.Fatal("一个生产文件都没扫到：判据失效（目录 / 后缀判定写错了）")
	}
}
