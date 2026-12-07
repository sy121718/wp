package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestRouterWithIsolation(t *testing.T) {
	r := New(nil)
	r.Use(func(c *Ctx) {
		c.Header().Add("X-Trace", "global")
		c.Next()
	})

	inlineMW := func(c *Ctx) {
		c.Header().Add("X-Trace", "inline")
		c.Next()
	}
	secondMW := func(c *Ctx) {
		c.Header().Add("X-Trace", "second")
		c.Next()
	}

	r.With(inlineMW).GET("/protected", func(c *Ctx) Result {
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	})
	r.With(inlineMW).With(secondMW).GET("/double", func(c *Ctx) Result {
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	})
	r.GET("/plain", func(c *Ctx) Result {
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	})

	cases := []struct {
		path string
		want string
	}{
		{"/protected", "global,inline"},
		{"/double", "global,inline,second"},
		{"/plain", "global"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", tc.path, rec.Code)
		}
		got := strings.Join(rec.Header().Values("X-Trace"), ",")
		if got != tc.want {
			t.Fatalf("%s: X-Trace want %q, got %q", tc.path, tc.want, got)
		}
	}
}

func TestRouterRouteNestingAndNamedLookup(t *testing.T) {
	r := New(nil)
	r.Route("/admin", func(admin *Router) {
		admin.Use(func(c *Ctx) {
			c.Header().Set("X-Admin", "1")
			c.Next()
		})
		admin.Route("/orders", func(orders *Router) {
			orders.GET("/", func(c *Ctx) Result {
				_, _ = c.Writer().Write([]byte("list"))
				return nil
			}).Name("admin.orders.list")
			orders.GET("/{id}", func(c *Ctx) Result {
				_, _ = c.Writer().Write([]byte("order:" + c.Param("id")))
				return nil
			}).Name("admin.orders.show")
		})
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders/42", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "order:42" || rec.Header().Get("X-Admin") != "1" {
		t.Fatalf("unexpected response: code=%d body=%q header=%q", rec.Code, rec.Body.String(), rec.Header().Get("X-Admin"))
	}

	got, err := r.URL("admin.orders.show", "id", "42")
	if err != nil || got != "/admin/orders/42" {
		t.Fatalf("named route URL want /admin/orders/42, got %q (err=%v)", got, err)
	}
}

func TestRouterStaticParamWildcardPrecedenceAndCombined405(t *testing.T) {
	r := New(nil)
	// 刻意先注册通配和参数路由，再注册静态路由，验证静态 > 参数 > 通配优先级。
	r.GET("/users/{path...}", func(c *Ctx) Result {
		_, _ = c.Writer().Write([]byte("wild:" + c.Param("path")))
		return nil
	})
	r.GET("/users/{id}", func(c *Ctx) Result {
		_, _ = c.Writer().Write([]byte("param:" + c.Param("id")))
		return nil
	})
	r.POST("/users/new", func(c *Ctx) Result {
		_, _ = c.Writer().Write([]byte("static-post-new"))
		return nil
	})

	// POST /users/new -> 静态精确命中
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/users/new", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "static-post-new" {
		t.Fatalf("POST /users/new got code=%d body=%q", rec.Code, rec.Body.String())
	}

	// GET /users/new -> 静态表只有 POST，必须落回动态树命中 GET /users/{id}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/new", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "param:new" {
		t.Fatalf("GET /users/new got code=%d body=%q", rec.Code, rec.Body.String())
	}

	// GET /users/a/b/c -> 命中通配路由
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/a/b/c", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "wild:a/b/c" {
		t.Fatalf("GET /users/a/b/c got code=%d body=%q", rec.Code, rec.Body.String())
	}

	// DELETE /users/new -> 405，且 Allow 必须合并静态 POST 与动态 GET
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/users/new", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE /users/new want 405, got %d", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != "GET, POST" {
		t.Fatalf("DELETE /users/new Allow want %q, got %q", "GET, POST", allow)
	}
}

func TestRouterSharedParamNodeDifferentNames(t *testing.T) {
	r := New(nil)
	r.GET("/items/{id}", func(c *Ctx) Result {
		_, _ = c.Writer().Write([]byte("id=" + c.Param("id")))
		return nil
	})
	r.POST("/items/{item_id}/publish", func(c *Ctx) Result {
		_, _ = c.Writer().Write([]byte("item_id=" + c.Param("item_id")))
		return nil
	})

	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/items/101", nil))
	if rec1.Body.String() != "id=101" {
		t.Fatalf("want id=101, got %q", rec1.Body.String())
	}

	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/items/202/publish", nil))
	if rec2.Body.String() != "item_id=202" {
		t.Fatalf("want item_id=202, got %q", rec2.Body.String())
	}
}

func TestRouterExplicitHeadPriorityOverGet(t *testing.T) {
	r := New(nil)
	// 先注册 GET，后注册显式 HEAD（静态与动态各一组）
	r.GET("/static-doc", func(c *Ctx) Result {
		c.Header().Set("X-From", "get")
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	})
	r.HEAD("/static-doc", func(c *Ctx) Result {
		c.Header().Set("X-From", "head")
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	})
	r.GET("/only-get/{id}", func(c *Ctx) Result {
		c.Header().Set("X-From", "get-"+c.Param("id"))
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	})
	r.GET("/dyn-doc/{id}", func(c *Ctx) Result {
		c.Header().Set("X-From", "get-"+c.Param("id"))
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	})
	r.HEAD("/dyn-doc/{id}", func(c *Ctx) Result {
		c.Header().Set("X-From", "head-"+c.Param("id"))
		c.Writer().WriteHeader(http.StatusOK)
		return nil
	})

	cases := []struct {
		path string
		want string
	}{
		{"/static-doc", "head"},
		{"/only-get/7", "get-7"},
		{"/dyn-doc/9", "head-9"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, tc.path, nil))
		if rec.Code != http.StatusOK || rec.Header().Get("X-From") != tc.want {
			t.Fatalf("HEAD %s: code=%d X-From=%q want %q", tc.path, rec.Code, rec.Header().Get("X-From"), tc.want)
		}
	}
}

func TestRouterRawPathTraversalFallback(t *testing.T) {
	r := New(nil)
	r.GET("/static/{path...}", func(c *Ctx) Result {
		_, _ = c.Writer().Write([]byte(c.Param("path")))
		return nil
	})

	req := httptest.NewRequest(http.MethodGet, "/static/../../etc/passwd", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "../../etc/passwd" {
		t.Fatalf("raw path fallback failed: code=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestRouterPooledCtxConcurrencySafety(t *testing.T) {
	r := New(nil)
	r.Use(func(c *Ctx) {
		c.Set("reqPath", c.Request().URL.Path)
		c.Assign("tag", c.Request().URL.Path)
		c.Next()
	})
	r.GET("/ping", func(c *Ctx) Result {
		if c.Param("id") != "" {
			t.Errorf("static route leaked param id=%q", c.Param("id"))
		}
		_, _ = c.Writer().Write([]byte(c.GetString("reqPath")))
		return nil
	})
	r.GET("/items/{id}/sub/{sub}", func(c *Ctx) Result {
		_, _ = c.Writer().Write([]byte(fmt.Sprintf("%s|%s|%s", c.Param("id"), c.Param("sub"), c.GetString("reqPath"))))
		return nil
	})

	var wg sync.WaitGroup
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				// 静态请求
				rec1 := httptest.NewRecorder()
				r.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/ping", nil))
				if rec1.Body.String() != "/ping" {
					t.Errorf("worker %d iter %d: static body=%q", worker, i, rec1.Body.String())
				}
				// 动态请求
				p := fmt.Sprintf("/items/%d/sub/s%d", worker, i)
				rec2 := httptest.NewRecorder()
				r.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, p, nil))
				want := fmt.Sprintf("%d|s%d|%s", worker, i, p)
				if rec2.Body.String() != want {
					t.Errorf("worker %d iter %d: dyn body=%q want %q", worker, i, rec2.Body.String(), want)
				}
				// 404 请求
				rec3 := httptest.NewRecorder()
				r.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/not-found", nil))
				if rec3.Code != http.StatusNotFound {
					t.Errorf("worker %d iter %d: 404 code=%d", worker, i, rec3.Code)
				}
			}
		}(g)
	}
	wg.Wait()
}
