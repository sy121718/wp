package web

import (
	"net/http"
	"slices"
	"testing"
)

func TestRouteChainKeepsGroupAndRouteOrder(t *testing.T) {
	var calls string
	var names []string
	mark := func(label string) Middleware { return func(c *Ctx) { calls += label; c.Next() } }
	root := func(c *Ctx) { names = slices.Clone(c.HandlerNames()); calls += "R"; c.Next() }
	r := New(nil)
	r.Use(root)
	g := r.Group("/x", mark("G"))
	end := func(*Ctx) Result { calls += "H"; return nil }
	a := g.GET("/a", mark("A"), end)
	g.GET("/b", end)
	g.With(mark("W")).GET("/c", end)
	a.Use(mark("1")).Use(mark("2"))
	g.Use(mark("N"))
	g.GET("/d", end)
	for _, tc := range []struct {
		method, path, order string
		status              int
	}{
		{"GET", "/x/a", "RGA12H", http.StatusNoContent},
		{"GET", "/x/b", "RGH", http.StatusNoContent},
		{"GET", "/x/c", "RGWH", http.StatusNoContent},
		{"GET", "/x/d", "RGNH", http.StatusNoContent},
		{"GET", "/missing", "R", http.StatusNotFound},
		{"POST", "/x/a", "R", http.StatusMethodNotAllowed},
	} {
		calls = ""
		rec := serve(r, tc.method, tc.path, nil, "")
		if rec.Code != tc.status || calls != tc.order {
			t.Fatalf("%s %s 请求状态 %d，执行链 %q，期望 %d 和 %q", tc.method, tc.path, rec.Code, calls, tc.status, tc.order)
		}
		if tc.status == http.StatusNoContent && (len(names) != len(calls) || names[0] != funcName(root) || names[len(names)-1] != funcName(end)) {
			t.Fatalf("处理器名称不匹配 %v", names)
		}
	}
	r.NoRoute(mark("X"), end)
	r.NoMethod(mark("Y"), end)
	calls = ""
	serve(r, "GET", "/missing", nil, "")
	serve(r, "POST", "/x/a", nil, "")
	if calls != "RXHRYH" {
		t.Fatalf("兜底链未按顺序执行 %q", calls)
	}
}

func TestRouteChainNamesAndReentry(t *testing.T) {
	r := New(nil)
	var calls string
	group := func(c *Ctx) { calls += "g"; c.Next(); c.Next(); calls += "G" }
	local := func(c *Ctx) { calls += "l" }
	stop := func(c *Ctx) { calls += "s"; c.AbortWithStatus(http.StatusForbidden) }
	end := func(*Ctx) Result { calls += "h"; return nil }
	r.Use(func(c *Ctx) {
		names := c.HandlerNames()
		for _, name := range names {
			if !c.HasHandler(name) {
				t.Fatalf("未命中链中全名 %s", name)
			}
		}
		wantGroup := c.FullPath() != ""
		if c.HasHandler(funcName(group)) != wantGroup || c.HasHandler(funcName(local)) != wantGroup || c.HasHandler(funcName(stop)) != (c.FullPath() == "/x/stop") {
			t.Fatalf("路由标记泄漏或缺失，%q %v", c.FullPath(), names)
		}
		names[0] = "mutated"
		if c.HasHandler("mutated") {
			t.Fatal("名称快照改写了共享链")
		}
		c.Next()
	})
	g := r.Group("/x", group)
	g.GET("/ok", local, end)
	g.GET("/stop", end).Use(local).Use(stop)
	r.NoRoute(group, local, end)
	for _, tc := range []struct {
		path, order string
		status      int
	}{
		{"/x/ok", "glhG", 204}, {"/x/stop", "glsG", 403}, {"/missing", "glhG", 200},
	} {
		calls = ""
		rec := serve(r, "GET", tc.path, nil, "")
		if calls != tc.order || rec.Code != tc.status {
			t.Fatalf("%s 顺序 %s 状态 %d", tc.path, calls, rec.Code)
		}
	}
}
