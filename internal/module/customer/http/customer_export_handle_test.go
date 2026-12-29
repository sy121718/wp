package customerhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestCustomerExportFailureClearsDownloadHeaders(t *testing.T) {
	r := web.New(nil)
	view.InstallOnRouter(r)
	rows := make([]*usercontract.CustomerResp, export.MaxRows+1)
	for i := range rows {
		rows[i] = &usercontract.CustomerResp{}
	}
	h := &CustomerHandle{}
	pages := r.Group("/admin")
	setupCustomerPages(pages, h)

	// 直接验证写流报错（超出 MaxRows，尚未写 body）时清理下载头并保留保护头。
	errRouter := web.New(nil)
	view.InstallOnRouter(errRouter)
	errRouter.Stream().GET("/customers/export", web.NoStore, func(c *web.Ctx) (web.Result, error) {
		return export.Serve(c, "customer", "customers", "客户", export.FormatCSV, customerExportColumns(), rows)
	})
	rec := httptest.NewRecorder()
	errRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/customers/export", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超限导出应返回 400，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != "" {
		t.Fatalf("失败响应不应残留 Content-Disposition：%q", cd)
	}
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "text/csv") {
		t.Fatalf("失败响应不应残留下载 Content-Type：%q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("失败响应应保留 Cache-Control: no-store，实际 %q", cc)
	}
	if xcto := rec.Header().Get("X-Content-Type-Options"); xcto != "nosniff" {
		t.Fatalf("失败响应应保留 nosniff，实际 %q", xcto)
	}

	// 验证真实注册路由在参数/权限失败前也携带 no-store。
	routeRec := httptest.NewRecorder()
	r.ServeHTTP(routeRec, httptest.NewRequest(http.MethodGet, "/admin/customers/export?format=bad", nil))
	if cc := routeRec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("/admin/customers/export 提前失败应带 no-store，实际 %q（status=%d）", cc, routeRec.Code)
	}
}
