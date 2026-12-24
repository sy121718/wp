package web

import "testing"

func BenchmarkViewRouteLookup(b *testing.B) {
	r := New(nil)
	for _, pattern := range []string{"/admin/items/list", "/admin/items/{id}"} {
		r.GET(pattern, func(*Ctx) {}).SetMeta("primary", 1).SetMeta("extra", 2)
	}
	for _, tc := range []struct{ name, path string }{{"static", "/admin/items/list"}, {"dynamic", "/admin/items/42"}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				match, ok := r.LookupRoute("GET", tc.path)
				pattern, primary, extra := match.Pattern, match.Meta("primary"), match.Meta("extra")
				if !ok || pattern == "" || primary != 1 || extra != 2 {
					b.Fatal("路由元数据不完整")
				}
			}
		})
		b.Run(tc.name+"/resource", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				pattern, ok := r.MatchRoute("GET", tc.path)
				if !ok || pattern == "" {
					b.Fatal("未找到资源路径")
				}
			}
		})
	}
}

func TestLookupRouteReturnsMetadataFromOneMatch(t *testing.T) {
	r := New(nil)
	handler := func(*Ctx) { t.Fatal("只读路由查询不应执行处理器") }
	r.GET("/items/{id}", handler).SetMeta("first", "dynamic").SetMeta("second", 17)
	r.GET("/items/new", handler).SetMeta("first", "static")
	r.POST("/items/{id}", handler).SetMeta("first", "write")
	for _, tc := range []struct {
		method, path, pattern, first string
		second                       any
	}{
		{" get ", "//items/42", "/items/{id}", "dynamic", 17},
		{"HEAD", "/items/99", "/items/{id}", "dynamic", 17},
		{"GET", "/items/new", "/items/new", "static", nil},
		{"POST", "/items/new", "/items/{id}", "write", nil},
	} {
		m, ok := r.LookupRoute(tc.method, tc.path)
		if !ok || m.Pattern != tc.pattern || m.Meta("first") != tc.first || m.Meta("second") != tc.second || m.Meta("missing") != nil {
			t.Errorf("%s %s 命中错误：%+v", tc.method, tc.path, m)
		}
	}
	for _, router := range []*Router{r, nil, New(nil)} {
		if m, ok := router.LookupRoute("PUT", "/items/1"); ok || m.Pattern != "" || m.Meta("first") != nil {
			t.Fatal("未命中应返回空结果")
		}
	}
}
