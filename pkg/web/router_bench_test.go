package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func buildBenchRouter() *Router {
	r := New(nil)
	// 模拟 3 层全局中间件（RequestID / Recovery / Logger）
	noopMW := func(c *Ctx) { c.Next() }
	r.Use(noopMW, noopMW, noopMW)

	okHandler := func(c *Ctx) Result {
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	}

	// 模拟 30 个后台模块，每个模块 10 条路由（共 300 条路由）
	admin := r.Group("/admin", noopMW, noopMW)
	for i := 0; i < 30; i++ {
		mod := admin.Group(fmt.Sprintf("/mod%02d", i))
		mod.GET("/items", okHandler)
		mod.POST("/items", okHandler)
		mod.GET("/items/new", okHandler)
		mod.GET("/items/export", okHandler)
		mod.GET("/items/{id}", okHandler)
		mod.POST("/items/{id}", okHandler)
		mod.DELETE("/items/{id}", okHandler)
		mod.GET("/items/{id}/edit", okHandler)
		mod.GET("/items/{id}/variants/{vid}", okHandler)
		mod.POST("/items/{id}/variants/{vid}/publish", okHandler)
	}
	r.GET("/static/{path...}", okHandler)
	return r
}

func buildSmallBenchRouter() *Router {
	r := New(nil)
	noopMW := func(c *Ctx) { c.Next() }
	r.Use(noopMW, noopMW)
	okHandler := func(c *Ctx) Result {
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	}
	for i := 0; i < 10; i++ {
		r.GET(fmt.Sprintf("/r%02d/items", i), okHandler)
	}
	return r
}

func BenchmarkRouter_Small10_HitMid(b *testing.B) {
	r := buildSmallBenchRouter()
	req := httptest.NewRequest(http.MethodGet, "/r04/items", nil)
	w := httptest.NewRecorder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Code = 0
		r.ServeHTTP(w, req)
	}
}

func BenchmarkRouter_StaticHit(b *testing.B) {
	r := buildBenchRouter()
	req := httptest.NewRequest(http.MethodGet, "/admin/mod25/items", nil)
	w := httptest.NewRecorder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Code = 0
		r.ServeHTTP(w, req)
	}
}

func BenchmarkRouter_DynamicParamHit(b *testing.B) {
	r := buildBenchRouter()
	req := httptest.NewRequest(http.MethodGet, "/admin/mod25/items/ord_12345/variants/var_99", nil)
	w := httptest.NewRecorder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Code = 0
		r.ServeHTTP(w, req)
	}
}

func BenchmarkRouter_WildcardHit(b *testing.B) {
	r := buildBenchRouter()
	req := httptest.NewRequest(http.MethodGet, "/static/assets/css/admin/theme.min.css", nil)
	w := httptest.NewRecorder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Code = 0
		r.ServeHTTP(w, req)
	}
}

func BenchmarkRouter_NotFound(b *testing.B) {
	r := buildBenchRouter()
	req := httptest.NewRequest(http.MethodGet, "/admin/mod99/unknown/path", nil)
	w := httptest.NewRecorder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Code = 0
		w.Body.Reset()
		r.ServeHTTP(w, req)
	}
}

func BenchmarkRouter_MethodNotAllowed(b *testing.B) {
	r := buildBenchRouter()
	req := httptest.NewRequest(http.MethodPut, "/admin/mod25/items", nil)
	w := httptest.NewRecorder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Code = 0
		w.Body.Reset()
		r.ServeHTTP(w, req)
	}
}

func buildSharedChainRouter(patterns []string) *Router {
	r := New(nil)
	next := func(c *Ctx) { c.Next() }
	r.Use(next, next, next, next, next, next, next, next)
	g := r.Group("/admin", next, next, next, next, next, next, next, next)
	end := func(c *Ctx) Result { c.WriteHeader(http.StatusOK); return nil }
	for i, pattern := range patterns {
		h := g.GET(pattern, end)
		if i%4 == 0 {
			h.Use(next)
		}
	}
	return r
}

func BenchmarkSharedRouteChain(b *testing.B) {
	patterns := make([]string, 1024)
	for i := range patterns {
		patterns[i] = fmt.Sprintf("/page%d", i)
	}
	b.Run("register", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			buildSharedChainRouter(patterns)
		}
	})
	r := buildSharedChainRouter(patterns)
	b.Run("dispatch", func(b *testing.B) {
		req := httptest.NewRequest(http.MethodGet, "/admin/page4", nil)
		w := httptest.NewRecorder()
		b.ReportAllocs()
		for b.Loop() {
			r.ServeHTTP(w, req)
		}
	})
}
