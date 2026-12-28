package seohttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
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
		{http.MethodGet, "/admin/traffic/index/snapshot-form", "/admin/traffic/index/snapshots", http.MethodPost},
		{http.MethodGet, "/admin/traffic/index/crawl-form", "/admin/traffic/index/crawl", http.MethodPost},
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
		if tc.method == http.MethodGet && tc.act == http.MethodPost {
			extra, ok := router.RouteMeta(tc.method, tc.path, mw.AdditionalAuthzKey)
			targets, typed := extra.(*[]mw.AuthzTarget)
			if !ok || !typed || len(*targets) != 1 || (*targets)[0] != (mw.AuthzTarget{Obj: "/api/analytics/summary", Act: http.MethodGet}) {
				t.Errorf("%s 缺少流量读取权限 %v", tc.path, extra)
			}
		}
		// 同一声明必须也能通过 MatchRouteMeta 按请求路径解析命中。
		pat, matchedMeta, matched := router.MatchRouteMeta(tc.method, tc.path, mw.RouteAuthzMetaKey)
		if !matched || pat != tc.path || matchedMeta != got {
			t.Errorf("MatchRouteMeta(%s %s) = (%q, %+v, %v)", tc.method, tc.path, pat, matchedMeta, matched)
		}
	}
}

func TestIndexingDrawerGrantsAndProject(t *testing.T) {
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	for _, rule := range [][4]string{
		{"101", "/api/analytics/summary", "GET", "analytics:view"},
		{"102", "/admin/traffic/index/snapshots", "POST", "traffic:index_import"},
		{"103", "/admin/traffic/index/crawl", "POST", "traffic:crawl"},
	} {
		if ok, err := enforcer.AddPolicy(rule[0], rule[1], rule[2], rule[3]); err != nil || !ok {
			t.Fatalf("授权失败 %v %v", rule, err)
		}
	}
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	view.InstallOnRouter(router)
	user := int64(101)
	router.Use(func(c *web.Ctx) { c.Set("user_id", user); c.Next() })
	setupSeoRoutes(router.Group("/admin"), nil, nil)
	if err := router.Group("/admin/traffic").BindViews(); err != nil {
		t.Fatal(err)
	}
	const project = "34eff766-855b-456d-94fa-790182dbf4f2"
	get := func(form string, status int) {
		path := "/admin/traffic/index/" + form + "-form?project=" + project
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status || status == http.StatusOK && !strings.Contains(w.Body.String(), `value="`+project+`"`) {
			t.Fatalf("用户 %d 访问 %s，得到 %d %.280s", user, path, w.Code, w.Body.String())
		}
	}
	for _, form := range []string{"snapshot", "crawl"} {
		for user = 101; user <= 103; user++ {
			get(form, http.StatusForbidden)
		}
	}
	for i, form := range []string{"snapshot", "crawl"} {
		user = int64(i + 102)
		if ok, err := enforcer.AddPolicy([]string{"102", "103"}[i], "/api/analytics/summary", "GET", "analytics:view"); err != nil || !ok {
			t.Fatalf("授予流量读取权限失败 %v", err)
		}
		get(form, http.StatusOK)
		get([]string{"crawl", "snapshot"}[i], http.StatusForbidden)
	}
}
