package seohttp

import (
	"net/http"
	"testing"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

// 直接挂载真实生产路由注册函数，断言全部 11 处 SEO/流量 Guard* 元数据与预期一一对应，
// 防止公共函数测试通过但业务模块实际接线遗漏或漂移。
func TestSeoProductionRoutesGuardMetadata(t *testing.T) {
	router := web.New(nil)
	admin := router.Group("/admin")
	setupSeoRoutes(admin, nil, nil)

	want := []struct {
		method, path, obj, act string
	}{
		{http.MethodGet, "/admin/system/traffic-bindings", "/api/sysconfig/get", http.MethodGet},
		{http.MethodPost, "/admin/system/traffic-bindings/save", "/api/sysconfig/system/save", http.MethodPost},
		{http.MethodGet, "/admin/traffic/indexing", "/api/analytics/summary", http.MethodGet},
		{http.MethodGet, "/admin/traffic/index/snapshot-form", "/api/analytics/summary", http.MethodGet},
		{http.MethodGet, "/admin/traffic/index/crawl-form", "/api/analytics/summary", http.MethodGet},
		{http.MethodGet, "/admin/traffic/index/summary", "/api/analytics/summary", http.MethodGet},
		{http.MethodGet, "/admin/traffic/index/reasons", "/api/analytics/summary", http.MethodGet},
		{http.MethodGet, "/admin/traffic/index/urls", "/api/analytics/summary", http.MethodGet},
		{http.MethodGet, "/admin/traffic/index/sitemap", "/api/analytics/summary", http.MethodGet},
		{http.MethodGet, "/admin/traffic/index/crawl", "/api/analytics/summary", http.MethodGet},
		{http.MethodGet, "/admin/traffic/index/crawl/evidence", "/api/analytics/summary", http.MethodGet},
	}

	for _, tc := range want {
		raw, ok := router.RouteMeta(tc.method, tc.path, mw.RouteAuthzMetaKey)
		if !ok {
			t.Errorf("生产路由 %s %s 缺少 Guard* 授权元数据", tc.method, tc.path)
			continue
		}
		got, ok := raw.(mw.AuthzTarget)
		if !ok || got.Obj != tc.obj || got.Act != tc.act {
			t.Errorf("生产路由 %s %s 授权元数据 = %+v, want {%s %s}", tc.method, tc.path, raw, tc.obj, tc.act)
		}
		// 同一声明必须也能通过 MatchRouteMeta 按请求路径解析命中。
		pat, matchedMeta, matched := router.MatchRouteMeta(tc.method, tc.path, mw.RouteAuthzMetaKey)
		if !matched || pat != tc.path || matchedMeta != got {
			t.Errorf("MatchRouteMeta(%s %s) = (%q, %+v, %v)", tc.method, tc.path, pat, matchedMeta, matched)
		}
	}
}
