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
