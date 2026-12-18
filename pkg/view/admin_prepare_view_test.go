package view

import (
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"testing"
)

type viewFixture struct {
	Title        string
	Projects     []string
	LoadFailed   bool
	LoadError    facing.Msg
	renamed      string
	RenamedField string `view:"CustomName"`
}

func TestViewMapFlattensExportedFields(t *testing.T) {
	v := &viewFixture{
		Title:        "新建商品",
		Projects:     []string{"p1", "p2"},
		LoadFailed:   true,
		LoadError:    facing.Msg{Key: "admin.products.prefailed", Fallback: "预览生成失败"},
		renamed:      "内部值",
		RenamedField: "带标签",
	}
	data := ViewMap(v)

	if data["Title"] != "新建商品" {
		t.Fatalf("Title 应摊平到一层键，实际 %#v", data["Title"])
	}
	if got, ok := data["Projects"].([]string); !ok || len(got) != 2 {
		t.Fatalf("Projects 应原样保留切片，实际 %#v", data["Projects"])
	}
	if data["LoadFailed"] != true {
		t.Fatalf("LoadFailed 应为 bool true（模板用它判失败分支），实际 %#v", data["LoadFailed"])
	}

	if msg, ok := data["LoadError"].(facing.Msg); !ok || msg.Key == "" {
		t.Fatalf("嵌套视图应原样保留结构体，实际 %#v", data["LoadError"])
	}
	if _, ok := data["Key"]; ok {
		t.Fatalf("嵌套结构体的字段不该被提升到根键")
	}
	if _, ok := data["renamed"]; ok {
		t.Fatalf("未导出字段不该进视图 map")
	}
	if data["CustomName"] != "带标签" {
		t.Fatalf("view 标签应覆盖键名，实际 %#v", data["CustomName"])
	}
	if _, ok := data["RenamedField"]; ok {
		t.Fatalf("带 view 标签的字段不应再以字段名出现")
	}
}

func TestViewMapNilAndMapPassthrough(t *testing.T) {
	if got := ViewMap(nil); len(got) != 0 {
		t.Fatalf("nil 视图应为空 map，实际 %#v", got)
	}
	var p *viewFixture
	if got := ViewMap(p); len(got) != 0 {
		t.Fatalf("nil 指针视图应为空 map，实际 %#v", got)
	}
	raw := map[string]any{"Projects": []string{"p1"}}
	if got := ViewMap(raw); got["Projects"] == nil {
		t.Fatalf("map[string]any 应原样透传，实际 %#v", got)
	}
	if got := ViewMap(map[string]any{"X": 1}); got["X"] != 1 {
		t.Fatalf("map[string]any 应原样透传，实际 %#v", got)
	}
}

func TestViewMapPanicsOnNonStruct(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("非结构体传入应 panic（写对了永不触发）")
		}
	}()
	ViewMap([]string{"a"})
}

func TestPrepareViewInjectsI18nAndFlattens(t *testing.T) {
	rec := httptest.NewRecorder()
	c := webtest.Context(nil, rec)
	c.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/products/new", nil))

	data := prepareView(c, &viewFixture{Title: "新建商品", Projects: []string{"p1"}})
	if data["Projects"] == nil {
		t.Fatalf("视图键应已摊平，实际 %#v", data)
	}
	if _, ok := data["t"].(func(string, string, ...any) string); !ok {
		t.Fatalf("应注入取词函数 t，实际 %#v", data["t"])
	}
	if _, ok := data["tf"]; ok {
		t.Fatalf("tf 已退役，模板只保留 t，不应再注入 tf")
	}
	if _, ok := data["tn"]; ok {
		t.Fatalf("tn 已退役，模板只保留 t，不应再注入 tn")
	}
	if _, ok := data["csrf_token"]; !ok {
		t.Fatalf("整页渲染入口必须带 csrf_token（表单提交靠它）")
	}
}

func TestPrepareFragmentSkipsNavTreeAndUserShell(t *testing.T) {
	prevPort := adminPort
	t.Cleanup(func() { SetAdminPort(prevPort) })

	navCalls := 0
	SetAdminPort(AdminPort{
		CSRFToken: func(_ *web.Ctx) string { return "csrf-frag" },
		NavTree: func(_ *web.Ctx) []AdminNavNode {
			navCalls++
			return []AdminNavNode{{ID: 1, Title: "概览", Path: "/admin/dashboard"}}
		},
		AssetVersion: func() string { return "v-test" },
	})

	newCtx := func(path string, isFrag bool) *web.Ctx {
		rec := httptest.NewRecorder()
		c := webtest.Context(nil, rec)
		c.SetRequest(httptest.NewRequest(http.MethodGet, path, nil))
		c.Set(PermSetKey, map[string]bool{"order.view": true})
		c.Set(ButtonsKey, map[string]bool{"order.export": true})
		if isFrag {
			c.Protocol = web.ProtocolHTMLFragment
			c.Set(ctxFragment, true)
		}
		return c
	}

	// 1. PrepareFragment 不触发 NavTree，但保留取词、CSRF、权限事实。
	c1 := newCtx("/admin/widgets/recent-orders", true)
	frag := PrepareFragment(c1, map[string]any{"Hello": "world"})
	if navCalls != 0 {
		t.Fatalf("PrepareFragment 不应调用 NavTree，实际 %d 次", navCalls)
	}
	for _, absent := range []string{"NavItems", "NavItemsJSON", "NavCurrentPath", "SidebarPinned", "CurrentUser"} {
		if _, ok := frag[absent]; ok {
			t.Fatalf("PrepareFragment 不应注入整页字段 %s，实际 %#v", absent, frag[absent])
		}
	}
	if frag["csrf_token"] != "csrf-frag" || frag["jsVer"] != "v-test" {
		t.Fatalf("PrepareFragment 缺少 csrf_token 或 jsVer: %#v", frag)
	}
	if perms, _ := frag["PermSet"].(map[string]bool); !perms["order.view"] {
		t.Fatalf("PrepareFragment 缺少 PermSet: %#v", frag["PermSet"])
	}
	if btns, _ := frag["Buttons"].(map[string]bool); !btns["order.export"] {
		t.Fatalf("PrepareFragment 缺少 Buttons: %#v", frag["Buttons"])
	}
	if _, ok := frag["t"].(func(string, string, ...any) string); !ok {
		t.Fatalf("PrepareFragment 缺少取词函数 t: %#v", frag["t"])
	}

	// 2. PrepareResult 在 Fragment 路由同样跳过 NavTree。
	c2 := newCtx("/admin/widgets/recent-orders", true)
	_, resFrag := PrepareResult(c2, false, web.Data{"Extra": 1}, &viewFixture{Title: "订单组件"})
	fragMap := resFrag.(map[string]any)
	if navCalls != 0 {
		t.Fatalf("Fragment 路由走 PrepareResult 不应调用 NavTree，实际 %d 次", navCalls)
	}
	if _, ok := fragMap["NavItems"]; ok {
		t.Fatalf("Fragment 路由走 PrepareResult 不应包含 NavItems")
	}

	// 3. PreparePage 与整页 PrepareResult 仍正常注入侧栏与当前用户。
	c3 := newCtx("/admin/dashboard", false)
	pageMap := PreparePage(c3, nil)
	if navCalls != 1 {
		t.Fatalf("PreparePage 应调用 NavTree 1 次，实际 %d 次", navCalls)
	}
	for _, present := range []string{"NavItems", "NavItemsJSON", "NavCurrentPath", "SidebarPinned", "CurrentUser"} {
		if _, ok := pageMap[present]; !ok {
			t.Fatalf("PreparePage 缺少整页字段 %s", present)
		}
	}
}

func TestCanAccessAndPrepareFragmentClosure(t *testing.T) {
	prevPort := adminPort
	t.Cleanup(func() { SetAdminPort(prevPort) })

	// 1. 未装配 AdminPort.CanAccess 时严格 fail-closed。
	SetAdminPort(AdminPort{})
	cNil := webtest.Context(nil, httptest.NewRecorder())
	if CanAccess(cNil, "/admin/orders/widgets/recent") {
		t.Fatal("未装配 CanAccess 端口时必须 fail-closed 返回 false")
	}

	// 2. 装配端口后：剥离查询串与锚点，拦截外链/伪协议/控制字符，按请求上下文绑定闭包。
	type portCall struct {
		path   string
		method string
	}
	var calls []portCall
	SetAdminPort(AdminPort{
		CanAccess: func(c *web.Ctx, path, method string) bool {
			calls = append(calls, portCall{path: path, method: method})
			return c.GetBool("allow_orders") && path == "/admin/orders/widgets/recent"
		},
	})

	cAllowed := webtest.Context(nil, httptest.NewRecorder())
	cAllowed.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil))
	cAllowed.Set("allow_orders", true)

	cDenied := webtest.Context(nil, httptest.NewRecorder())
	cDenied.SetRequest(httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil))

	for _, bad := range []string{
		"",
		"javascript:alert(1)",
		"https://evil.test/admin/orders/widgets/recent",
		"//evil.test/admin/orders/widgets/recent",
		"relative/path",
		"/admin/orders\\evil",
		"/admin/orders\n",
	} {
		if CanAccess(cAllowed, bad) {
			t.Fatalf("非法路径 %q 必须被拒绝", bad)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("非法路径不应进入端口回调，实际记录 %#v", calls)
	}

	// 默认方法为 GET；空白方法同样按默认 GET；合法方法统一大写并透传。
	const allowedPath = "/admin/orders/widgets/recent"
	validMethods := []struct {
		name   string
		method []string
		want   string
	}{
		{"省略方法默认 GET", nil, http.MethodGet},
		{"空白方法默认 GET", []string{"   "}, http.MethodGet},
		{"小写带空白 POST 规范化", []string{" post "}, http.MethodPost},
		{"混合大小写 PUT 规范化", []string{"PuT"}, http.MethodPut},
		{"小写 PATCH 规范化", []string{"patch"}, http.MethodPatch},
		{"DELETE 透传", []string{http.MethodDelete}, http.MethodDelete},
	}
	for _, tc := range validMethods {
		calls = nil
		if !CanAccess(cAllowed, allowedPath, tc.method...) {
			t.Fatalf("%s：应放行授权路径", tc.name)
		}
		if len(calls) != 1 || calls[0].path != allowedPath || calls[0].method != tc.want {
			t.Fatalf("%s：期望端口恰好收到 (%s, %s)，实际 %#v", tc.name, allowedPath, tc.want, calls)
		}
	}

	// 非法方法在进入端口前拒绝，且不记录调用。
	calls = nil
	for _, badMethod := range []string{"HEAD", "OPTIONS", "TRACE", "CONNECT", "FOO", "GET POST"} {
		if CanAccess(cAllowed, allowedPath, badMethod) {
			t.Fatalf("非法方法 %q 必须被拒绝", badMethod)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("非法方法不应进入端口回调，实际记录 %#v", calls)
	}

	fragAllowed := PrepareFragment(cAllowed, nil)
	fnAllowed, ok := fragAllowed["canAccess"].(func(string, ...string) bool)
	if !ok {
		t.Fatalf("PrepareFragment 应注入 canAccess 闭包，实际 %T", fragAllowed["canAccess"])
	}
	calls = nil
	if !fnAllowed("/admin/orders/widgets/recent?range=7d#top") {
		t.Fatal("带查询串的授权路径应剥离查询串后放行")
	}
	if len(calls) != 1 || calls[0].path != allowedPath || calls[0].method != http.MethodGet {
		t.Fatalf("期望剥离查询串后传给端口为 (%s, GET)，实际 %#v", allowedPath, calls)
	}
	calls = nil
	if !fnAllowed("/admin/orders/widgets/recent?range=7d", "post") {
		t.Fatal("二参闭包应按 POST 放行授权路径")
	}
	if len(calls) != 1 || calls[0].path != allowedPath || calls[0].method != http.MethodPost {
		t.Fatalf("闭包应透传 POST，实际 %#v", calls)
	}
	calls = nil
	if fnAllowed(allowedPath, "HEAD") {
		t.Fatal("闭包应拒绝非法方法 HEAD")
	}
	if len(calls) != 0 {
		t.Fatalf("闭包的非法方法不应进入端口回调，实际 %#v", calls)
	}
	if fnAllowed("/admin/products/widgets/dimensions") {
		t.Fatal("未授权路径应返回 false")
	}

	fragDenied := PrepareFragment(cDenied, nil)
	fnDenied, ok := fragDenied["canAccess"].(func(string, ...string) bool)
	if !ok {
		t.Fatalf("PrepareFragment 应注入 canAccess 闭包，实际 %T", fragDenied["canAccess"])
	}
	if fnDenied(allowedPath) {
		t.Fatal("无权请求的独立闭包应返回 false")
	}
	// 确认两个请求的闭包互不串线。
	if !fnAllowed(allowedPath) {
		t.Fatal("已授权请求闭包不应受后续无权请求影响")
	}
}
