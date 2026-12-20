package routers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestViewPortsAuthzResolvesAliasesDynamicPatternsAndPolicyChanges(t *testing.T) {
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatalf("构造测试 Casbin Enforcer 失败: %v", err)
	}
	restoreEnforcer := casbin.InstallEnforcerForTest(enforcer)
	t.Cleanup(restoreEnforcer)
	t.Cleanup(func() {
		mw.ClearRouteAuthz()
		pageview.SetAdminPort(pageview.AdminPort{})
	})

	mw.ClearRouteAuthz()
	router := web.New(nil)
	noop := func(c *web.Ctx) { c.Writer().WriteHeader(http.StatusOK) }

	// 复现路由装配期登记的唯一授权别名与动态参数路由。
	admin := router.Group("/admin")
	admin.GET("/traffic/index/crawl/evidence", noop)
	admin.GET("/traffic/index/sitemap", noop)
	admin.GET("/traffic/index/crawl", noop)
	admin.GET("/system/traffic-bindings", noop)
	admin.POST("/system/traffic-bindings/save", noop)
	admin.GET("/inventory/stock", noop)
	admin.GET("/inventory/adjust", noop)
	admin.GET("/products/{id}", noop)
	admin.GET("/items/{id}/summary", noop)

	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/crawl/evidence", "/api/analytics/summary", http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/sitemap", "/api/analytics/summary", http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/crawl", "/api/analytics/summary", http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/system/traffic-bindings", "/api/sysconfig/get", http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodPost, "/admin/system/traffic-bindings/save", "/api/sysconfig/system/save", http.MethodPost)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/inventory/stock", "/api/inventory/stock/change", http.MethodPost)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/inventory/adjust", "/api/inventory/stock/change", http.MethodPost)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/items/{id}/summary", "/api/items/summary", http.MethodGet)

	wireViewPorts(router, false)

	// 真实 Casbin 策略：role_reader 激活，含 analytics/sysconfig 读与 inventory stock POST 写。
	if _, err := enforcer.AddRoleForUser("101", "role_reader"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddNamedGroupingPolicy("g2", "role_reader", "active"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddPolicy("role_reader", "/api/analytics/summary", "GET", "analytics.read"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddPolicy("role_reader", "/api/sysconfig/get", "GET", "sysconfig.read"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddPolicy("role_reader", "/api/inventory/stock/change", "POST", "inventory.stock"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddPolicy("role_reader", "/admin/products/{id}", "GET", "product.read"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddPolicy("role_reader", "/api/items/summary", "GET", "items.summary"); err != nil {
		t.Fatal(err)
	}

	probe := func(uid int64, path string, method ...string) bool {
		var allowed bool
		r := web.New(nil)
		r.GET("/probe", func(c *web.Ctx) {
			if uid > 0 {
				c.Set("user_id", uid)
			}
			allowed = pageview.CanAccess(c, path, method...)
			c.Writer().WriteHeader(http.StatusOK)
		})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", nil))
		return allowed
	}

	// 1. 未登录严格 fail-closed。
	if probe(0, "/admin/traffic/index/sitemap") {
		t.Fatal("未登录用户不应通过 CanAccess")
	}

	// 2. 四个 SEO/流量 Widget 仅凭真实 src 即可命中对应 Casbin 别名。
	for _, p := range []string{
		"/admin/traffic/index/crawl/evidence?project=p1",
		"/admin/traffic/index/sitemap?project=p1",
		"/admin/traffic/index/crawl?project=p1&run=7",
		"/admin/system/traffic-bindings?project=p1",
	} {
		if !probe(101, p) {
			t.Errorf("期望 role_reader 可访问 %s", p)
		}
	}

	// 3. 写端点未授权时严格拒绝；授权后立即生效。
	if probe(101, "/admin/system/traffic-bindings/save", http.MethodPost) {
		t.Fatal("未授权 POST /api/sysconfig/system/save 时不应放行")
	}
	if _, err := enforcer.AddPolicy("role_reader", "/api/sysconfig/system/save", "POST", "sysconfig.save"); err != nil {
		t.Fatal(err)
	}
	if !probe(101, "/admin/system/traffic-bindings/save", http.MethodPost) {
		t.Fatal("授予策略后应立即放行 /admin/system/traffic-bindings/save")
	}
	if _, err := enforcer.RemovePolicy("role_reader", "/api/sysconfig/system/save", "POST", "sysconfig.save"); err != nil {
		t.Fatal(err)
	}
	if probe(101, "/admin/system/traffic-bindings/save", http.MethodPost) {
		t.Fatal("撤回策略后应立即拒绝（不得跨请求缓存）")
	}

	// 4. 库存页维持 POST /api/inventory/stock/change 语义。
	if !probe(101, "/admin/inventory/stock") || !probe(101, "/admin/inventory/adjust") {
		t.Fatal("具备 POST /api/inventory/stock/change 的角色应可访问库存页与调整抽屉")
	}
	if probe(202, "/admin/inventory/stock") {
		t.Fatal("无策略用户不应访问库存页")
	}

	// 5. 动态 {id} 路径归一化与别名解析。
	if !probe(101, "/admin/products/42") {
		t.Fatal("动态路由 /admin/products/42 应归一化到 /admin/products/{id} 放行")
	}
	if !probe(101, "/admin/items/99/summary") {
		t.Fatal("动态别名路由 /admin/items/99/summary 应映射到 /api/items/summary 放行")
	}
	if probe(101, "/admin/products/42", http.MethodPost) {
		t.Fatal("方法不匹配时不应放行")
	}
}
