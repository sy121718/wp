package web

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// traceMiddleware 记录执行顺序，用于断言兜底链里全局与声明处中间件的先后。
func traceMiddleware(order *[]string, name string) Middleware {
	return func(c *Ctx) {
		*order = append(*order, name)
		c.Next()
	}
}

// 404 兜底必须继承全局中间件链（AGENTS.md 不变量 1：访问面守卫 fail closed）。
//
// 访问守卫、限流、缓存都在 Use 里接线。只拼 NoRoute 声明处的中间件时，
// 「未命中路由」的请求（`/about` 这种由发布状态决定、不注册路由的访问面路径，
// 以及 `/about/guard.json` 这类守卫元数据）会整条绕过守卫直接落到兜底处理器上。
func TestNoRouteInheritsGlobalMiddleware(t *testing.T) {
	var order []string
	r := New(nil)
	r.Use(traceMiddleware(&order, "global"))
	r.GET("/exists", func(c *Ctx) { c.String(http.StatusOK, "exists") })
	r.NoRoute(traceMiddleware(&order, "declared"), func(c *Ctx) {
		c.String(http.StatusOK, "fallback")
	})

	rec := serve(r, http.MethodGet, "/missing", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "fallback" {
		t.Fatalf("404 兜底未生效: code=%d body=%q", rec.Code, rec.Body.String())
	}
	// 顺序与 register 一致：先全局、后声明处。
	if len(order) != 2 || order[0] != "global" || order[1] != "declared" {
		t.Fatalf("兜底中间件链执行顺序=%v，期望 [global declared]", order)
	}
}

// 全局守卫在未命中路径上仍然能拦住兜底：这是上面继承关系真正要保证的行为。
func TestNoRouteGlobalGuardCanBlockFallback(t *testing.T) {
	const blockedPath = "/about/guard.json"
	r := New(nil)
	r.Use(func(c *Ctx) {
		if c.Request().URL.Path == blockedPath {
			c.String(http.StatusForbidden, "blocked")
			c.Abort()
			return
		}
		c.Next()
	})
	r.NoRoute(func(c *Ctx) { c.String(http.StatusOK, "CONTENT") })

	rec := serve(r, http.MethodGet, blockedPath, nil, "")
	if rec.Code != http.StatusForbidden || rec.Body.String() != "blocked" {
		t.Fatalf("全局守卫未拦住未命中路径: code=%d body=%q", rec.Code, rec.Body.String())
	}
	// 守卫放行的未命中路径仍要落到兜底处理器（不是被守卫整体吞掉）。
	rec = serve(r, http.MethodGet, "/blog", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "CONTENT" {
		t.Fatalf("放行路径应落到兜底: code=%d body=%q", rec.Code, rec.Body.String())
	}
}

// 405 兜底同源：路径存在但方法不匹配时，全局中间件也必须先执行。
func TestNoMethodInheritsGlobalMiddleware(t *testing.T) {
	var order []string
	r := New(nil)
	r.Use(traceMiddleware(&order, "global"))
	r.POST("/form", func(c *Ctx) { c.String(http.StatusOK, "posted") })
	r.NoMethod(traceMiddleware(&order, "declared"), func(c *Ctx) {
		c.String(http.StatusMethodNotAllowed, "no method")
	})

	rec := serve(r, http.MethodGet, "/form", nil, "")
	if rec.Code != http.StatusMethodNotAllowed || rec.Body.String() != "no method" {
		t.Fatalf("405 兜底未生效: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if len(order) != 2 || order[0] != "global" || order[1] != "declared" {
		t.Fatalf("405 兜底中间件链执行顺序=%v，期望 [global declared]", order)
	}
}

// 没声明 NoRoute 时，未命中路径也必须先过全局中间件链：守卫不能因为
// 「这条路径压根没注册」而变成盲区（与 AccessGuard 那条洞是同一安全口径）。
func TestDefaultFallbackRunsGlobalMiddleware(t *testing.T) {
	var order []string
	r := New(nil)
	r.Use(func(c *Ctx) {
		order = append(order, "global")
		if c.Request().URL.Path == "/about/guard.json" {
			c.String(http.StatusForbidden, "blocked")
			c.Abort()
			return
		}
		c.Next()
	})
	r.GET("/exists", func(c *Ctx) { c.String(http.StatusOK, "exists") })

	rec := serve(r, http.MethodGet, "/about/guard.json", nil, "")
	if rec.Code != http.StatusForbidden || rec.Body.String() != "blocked" {
		t.Fatalf("默认 404 未先过守卫：code=%d body=%q", rec.Code, rec.Body.String())
	}
	// 守卫放行的未命中路径仍走默认 404 出口。
	rec = serve(r, http.MethodGet, "/missing", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("默认兜底应为 404，得到 %d", rec.Code)
	}
	// 方法不匹配（405）同样先过守卫。
	before := len(order)
	rec = serve(r, http.MethodPost, "/exists", nil, "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("405 应为 405，得到 %d", rec.Code)
	}
	if len(order) == before {
		t.Fatal("默认 405 未经全局中间件链")
	}
}

// 组根挂载必须剥掉组前缀：`Group("/storage").StaticFS("/")` 下文件在
// <root>/<name>，不是 <root>/storage/<name>（internal/routers 对 /site、/static、
// /storage 都是这个形状）。
func TestGroupStaticFSServesFilesUnderGroupPrefix(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "plain.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := New(nil)
	r.Group("/storage").StaticFS("/", http.Dir(root))

	rec := serve(r, http.MethodGet, "/storage/plain.txt", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Fatalf("组根挂载未取到文件：code=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec := serve(r, http.MethodGet, "/plain.txt", nil, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("组外路径不该命中：%d", rec.Code)
	}
}

// 显式注册的 HEAD 必须优先于 GET 复用，与注册顺序无关。
func TestExplicitHeadRouteWinsOverGetFallback(t *testing.T) {
	r := New(nil)
	r.GET("/asset", func(c *Ctx) { c.String(http.StatusOK, "GET-BODY") })
	r.HEAD("/asset", func(c *Ctx) {
		c.SetHeader("X-Handler", "head")
		c.WriteHeader(http.StatusOK)
	})

	rec := serve(r, http.MethodHead, "/asset", nil, "")
	if rec.Header().Get("X-Handler") != "head" || rec.Body.Len() != 0 {
		t.Fatalf("HEAD 未拿到自己的处理器：header=%q body=%q", rec.Header().Get("X-Handler"), rec.Body.String())
	}
	// 没有 HEAD 路由时仍复用 GET（HTTP 语义保留）。
	r2 := New(nil)
	r2.GET("/only-get", func(c *Ctx) { c.String(http.StatusOK, "GET") })
	if rec := serve(r2, http.MethodHead, "/only-get", nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("无 HEAD 路由时应复用 GET，得到 %d", rec.Code)
	}
}
