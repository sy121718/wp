package producthttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestProductExportFailureClearsDownloadHeaders(t *testing.T) {
	rows := make([]productExportRow, export.MaxRows+1)
	for i := range rows {
		rows[i] = productExportRow{Item: &productdto.ProductResp{}}
	}

	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Stream().GET("/products/export", web.NoStore, func(c *web.Ctx) (web.Result, error) {
		return export.Serve(c, "product", "products-proj-123", "商品", export.FormatJSON, productExportColumns(), rows)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/products/export", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超限导出应返回 400，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != "" {
		t.Fatalf("失败响应不应残留 Content-Disposition：%q", cd)
	}
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "spreadsheetml") {
		t.Fatalf("失败响应不应残留下载 Content-Type：%q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("失败响应应保留 Cache-Control: no-store，实际 %q", cc)
	}
	if xcto := rec.Header().Get("X-Content-Type-Options"); xcto != "nosniff" {
		t.Fatalf("失败响应应保留 nosniff，实际 %q", xcto)
	}

	// 验证真实注册路由在鉴权/参数失败前也携带 no-store。
	routeRouter := web.New(nil)
	view.InstallOnRouter(routeRouter)
	registerProductListPages(routeRouter.Group("/admin"), &ProductHandle{})
	routeRec := httptest.NewRecorder()
	routeRouter.ServeHTTP(routeRec, httptest.NewRequest(http.MethodGet, "/admin/products/export", nil))
	if cc := routeRec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("/admin/products/export 提前失败应带 no-store，实际 %q（status=%d）", cc, routeRec.Code)
	}
}
