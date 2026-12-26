package orderhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestOrderExportFailureClearsDownloadHeaders(t *testing.T) {
	rows := make([]orderdto.OrderExportRow, export.MaxRows+1)

	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Stream().GET("/orders/export", web.NoStore, func(c *web.Ctx) (web.Result, error) {
		return export.Serve(c, "order", "orders-proj-123", "订单", export.FormatJSON, orderExportColumns(), rows)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/orders/export", nil))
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

	// 验证真实注册路由（含访客订单路由）前置携带 no-store。
	routeRouter := web.New(nil)
	view.InstallOnRouter(routeRouter)
	setupOrderPublicRoutes(routeRouter, visitorExportOrderStub{})
	pubRec := httptest.NewRecorder()
	routeRouter.ServeHTTP(pubRec, httptest.NewRequest(http.MethodGet, "/api/site/orders", nil))
	if cc := pubRec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("/api/site/orders 提前失败应带 no-store，实际 %q（status=%d）", cc, pubRec.Code)
	}
}

type visitorExportOrderStub struct {
	ordercontract.VisitorOrderPort
}
