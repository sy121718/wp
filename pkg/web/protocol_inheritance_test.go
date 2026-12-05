package web

import "testing"

// 协议声明可能来自路由组（Group("/admin", view.HTMLPage, ...)）或路由本身。
// 组声明必须被子路由继承，路由级声明覆盖组级默认 —— 缺了继承，后台页面在
// 401/403 时会退回 JSX 数据信封而不是 HTML 错误页。
func TestGroupProtocolIsInheritedAndOverridden(t *testing.T) {
	page := func(c *Ctx) { c.Next() }
	fragment := func(c *Ctx) { c.Next() }
	MarkProtocol(page, ProtocolHTMLPage)
	MarkProtocol(fragment, ProtocolHTMLFragment)

	r := New(nil)
	admin := r.Group("/admin", page)
	admin.GET("/list", func(c *Ctx) {})
	admin.GET("/drawer", fragment, func(c *Ctx) {})
	r.GET("/data", func(c *Ctx) {})

	type want struct {
		protocol Protocol
		declared bool
	}
	expect := map[string]want{
		"/admin/list":   {ProtocolHTMLPage, true},
		"/admin/drawer": {ProtocolHTMLFragment, true},
		"/data":         {ProtocolHTMLPage, false},
	}
	byPath := make(map[string]*route, len(*r.routes))
	for _, rt := range *r.routes {
		byPath[rt.pattern] = rt
	}
	for path, tc := range expect {
		rt, ok := byPath[path]
		if !ok {
			t.Fatalf("路由 %s 未注册", path)
		}
		if rt.declared != tc.declared {
			t.Fatalf("%s declared=%v，期望 %v", path, rt.declared, tc.declared)
		}
		if rt.protocol != tc.protocol {
			t.Fatalf("%s protocol=%v，期望 %v", path, rt.protocol, tc.protocol)
		}
	}
}

// 组级声明的协议必须出现在请求期上下文：声明丢失时失败出口会退回 JSON。
func TestGroupProtocolReachesRequestContext(t *testing.T) {
	page := func(c *Ctx) { c.Next() }
	MarkProtocol(page, ProtocolHTMLPage)

	r := New(nil)
	var probe ProtocolDeclaredProbe
	r.Group("/admin", page).GET("/list", func(c *Ctx) {
		probe = ProtocolDeclaredProbe{ok: c.ProtocolDeclared(), protocol: c.Protocol}
	})
	_ = serve(r, "GET", "/admin/list", nil, "")
	if !probe.ok {
		t.Fatal("组声明的 HTMLPage 未传入请求上下文")
	}
	if probe.protocol != ProtocolHTMLPage {
		t.Fatalf("请求期协议=%v，期望 HTMLPage", probe.protocol)
	}
}

type ProtocolDeclaredProbe struct {
	ok       bool
	protocol Protocol
}
