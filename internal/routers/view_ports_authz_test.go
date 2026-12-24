package routers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqscope"
)

func TestViewPortsAuthzSingleSourceIsolationConflictAndRealMiddleware(t *testing.T) {
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatalf("构造测试 Casbin Enforcer 失败: %v", err)
	}
	restoreEnforcer := casbin.InstallEnforcerForTest(enforcer)
	t.Cleanup(restoreEnforcer)
	t.Cleanup(func() {
		pageview.SetAdminPort(pageview.AdminPort{})
	})

	router := web.New(nil)
	router.Use(func(c *web.Ctx) {
		if c.QueryValue("uid") == "101" {
			c.Set("user_id", int64(101))
		}
		c.Next()
	})
	okHandler := func(c *web.Ctx) { c.Writer().WriteHeader(http.StatusOK) }

	// 单一声明：mw.Guard* 同时挂载真实中间件与渲染侧授权元数据（零重复路径、零全局别名表）。
	admin := router.Group("/admin")
	mw.GuardFragment(admin.GET("/traffic/index/crawl/evidence", okHandler), "/api/analytics/summary")
	mw.GuardFragment(admin.GET("/traffic/index/sitemap", okHandler), "/api/analytics/summary")
	mw.GuardFragment(admin.GET("/traffic/index/crawl", okHandler), "/api/analytics/summary")
	mw.GuardFragment(admin.POST("/traffic/index/crawl", okHandler), "/admin/traffic/index/crawl")
	mw.GuardFragment(admin.GET("/system/traffic-bindings", okHandler), "/api/sysconfig/get")
	mw.GuardFragment(admin.POST("/system/traffic-bindings/save", okHandler), "/api/sysconfig/system/save")
	mw.GuardPageAs(admin.GET("/inventory/stock", okHandler), "/api/inventory/stock/change", http.MethodPost)
	mw.GuardPageAs(admin.GET("/inventory/adjust", okHandler), "/api/inventory/stock/change", http.MethodPost)
	admin.GET("/products/{id}", okHandler)
	mw.GuardFragment(admin.GET("/items/{id}/summary", okHandler), "/api/items/summary")

	admin.GET("/items/{id}/audit", mw.CasbinMiddlewareForPath("/api/items/summary"),
		mw.CasbinMiddlewareForPathAs("/api/items/audit", "POST"), mw.CasbinMiddlewareForPath("/api/analytics/summary"), okHandler)

	// 冲突声明必须 panic，禁止静默覆盖。
	t.Run("冲突声明 panic", func(t *testing.T) {
		rConflict := web.New(nil)
		rh := rConflict.GET("/admin/dup", okHandler)
		mw.GuardFragment(rh, "/api/a")
		defer func() {
			if recover() == nil {
				t.Fatal("同一条路由重复声明不同授权目标时应 panic")
			}
		}()
		mw.GuardFragment(rh, "/api/b")
	})

	wireViewPorts(router, false)

	// 真实 Casbin 策略。
	if _, err := enforcer.AddRoleForUser("101", "role_reader"); err != nil {
		t.Fatal(err)
	}
	if _, err := enforcer.AddNamedGroupingPolicy("g2", "role_reader", "active"); err != nil {
		t.Fatal(err)
	}
	for _, p := range [][3]string{
		{"/api/analytics/summary", "GET", "analytics.read"},
		{"/api/sysconfig/get", "GET", "sysconfig.read"},
		{"/api/inventory/stock/change", "POST", "inventory.stock"},
		{"/admin/products/{id}", "GET", "product.read"},
		{"/api/items/summary", "GET", "items.summary"},
	} {
		if _, err := enforcer.AddPolicy("role_reader", p[0], p[1], p[2]); err != nil {
			t.Fatal(err)
		}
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
	serveStatus := func(method, target string) int {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
		return rec.Code
	}

	// 1. 同一声明同时驱动 CanAccess 与真实 HTTP 中间件结果。
	if !probe(101, "/admin/traffic/index/crawl?project=p1") || serveStatus(http.MethodGet, "/admin/traffic/index/crawl?uid=101") != http.StatusOK {
		t.Fatal("GET /admin/traffic/index/crawl 应同时在渲染与中间件放行")
	}
	// 同路径不同方法：POST /admin/traffic/index/crawl 不得沿用 GET 授权。
	if probe(101, "/admin/traffic/index/crawl", http.MethodPost) || serveStatus(http.MethodPost, "/admin/traffic/index/crawl?uid=101") != http.StatusForbidden {
		t.Fatal("POST /admin/traffic/index/crawl 不应沿用 GET 读权限")
	}
	// 未授权写入口：CanAccess 与中间件一致拒绝；授权后立即放行；撤回后立即拒绝。
	if probe(101, "/admin/system/traffic-bindings/save", http.MethodPost) || serveStatus(http.MethodPost, "/admin/system/traffic-bindings/save?uid=101") != http.StatusForbidden {
		t.Fatal("未授权 traffic-bindings/save 应一致拒绝")
	}
	if _, err := enforcer.AddPolicy("role_reader", "/api/sysconfig/system/save", "POST", "sysconfig.save"); err != nil {
		t.Fatal(err)
	}
	if !probe(101, "/admin/system/traffic-bindings/save", http.MethodPost) || serveStatus(http.MethodPost, "/admin/system/traffic-bindings/save?uid=101") != http.StatusOK {
		t.Fatal("授予策略后 traffic-bindings/save 应立即一致放行")
	}
	if _, err := enforcer.RemovePolicy("role_reader", "/api/sysconfig/system/save", "POST", "sysconfig.save"); err != nil {
		t.Fatal(err)
	}
	if probe(101, "/admin/system/traffic-bindings/save", http.MethodPost) || serveStatus(http.MethodPost, "/admin/system/traffic-bindings/save?uid=101") != http.StatusForbidden {
		t.Fatal("撤回策略后 traffic-bindings/save 应立即一致拒绝")
	}

	// 2. 库存页维持 POST /api/inventory/stock/change 语义。
	if !probe(101, "/admin/inventory/stock") || serveStatus(http.MethodGet, "/admin/inventory/stock?uid=101") != http.StatusOK {
		t.Fatal("库存详情页与中间件应一致放行")
	}
	if probe(0, "/admin/inventory/stock") || serveStatus(http.MethodGet, "/admin/inventory/stock") != http.StatusUnauthorized {
		t.Fatal("未登录访问库存详情页应一致拒绝")
	}

	// 3. 动态 {id} 路径归一化与别名。
	if !probe(101, "/admin/products/42") || !probe(101, "/admin/items/99/summary") {
		t.Fatal("动态路径 {id} 归一化与别名解析失败")
	}
	if serveStatus(http.MethodGet, "/admin/items/99/summary?uid=101") != http.StatusOK {
		t.Fatal("动态路径真实中间件放行失败")
	}

	// 附加守卫必须全部满足。请求内只复用同一身份、同一授权目标的判断。
	const audit = "/admin/items/42/audit"
	if probe(101, audit) || serveStatus(http.MethodGet, audit+"?uid=101") != http.StatusForbidden {
		t.Fatal("缺少其中一项附加权限应拒绝")
	}
	if _, err := enforcer.AddPolicy("role_reader", "/api/items/audit", "POST", "audit"); err != nil {
		t.Fatal(err)
	}
	if serveStatus(http.MethodGet, audit+"?uid=101") != http.StatusOK {
		t.Fatal("附加权限齐全时应放行")
	}
	cached := web.New(nil)
	cached.Use(reqscope.Middleware())
	cached.GET("/probe", func(c *web.Ctx) {
		c.Set("user_id", int64(101))
		if !pageview.CanAccess(c, audit) {
			t.Fatal("附加授权齐全时模板应放行")
		}
		if _, err := enforcer.RemovePolicy("role_reader", "/api/items/audit", "POST", "audit"); err != nil {
			t.Fatal(err)
		}
		if !pageview.CanAccess(c, "/admin/items/99/audit") {
			t.Fatal("同请求同授权目标应复用首次决策")
		}
		c.Set("user_id", int64(102))
		if pageview.CanAccess(c, audit) {
			t.Fatal("不可复用其他身份的授权")
		}
	})
	cached.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/probe", nil))
	if probe(101, audit) || serveStatus("GET", audit+"?uid=101") != http.StatusForbidden {
		t.Fatal("新请求不得复用撤销前的授权")
	}

	// 4. 两套 Router 实例完全隔离，互不污染。
	router2 := web.New(nil)
	mw.GuardFragment(router2.Group("/admin").GET("/traffic/index/sitemap", okHandler), "/api/denied-only-in-router2")
	_, meta1, ok1 := router.MatchRouteMeta(http.MethodGet, "/admin/traffic/index/sitemap", mw.RouteAuthzMetaKey)
	_, meta2, ok2 := router2.MatchRouteMeta(http.MethodGet, "/admin/traffic/index/sitemap", mw.RouteAuthzMetaKey)
	if !ok1 || !ok2 {
		t.Fatal("两套 Router 实例都应命中各自元数据")
	}
	if meta1.(mw.AuthzTarget).Obj != "/api/analytics/summary" || meta2.(mw.AuthzTarget).Obj != "/api/denied-only-in-router2" {
		t.Fatalf("两套 Router 实例发生元数据串扰: r1=%v r2=%v", meta1, meta2)
	}
}
