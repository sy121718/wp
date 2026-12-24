package web

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"go_wp/pkg/facing"
	"go_wp/pkg/jsonx"
)

type directCatalog struct {
	spyBlockRenderer
	declarations map[string]ViewBinding
}

func (d *directCatalog) ViewDeclarations() (map[string]ViewBinding, error) {
	return d.declarations, nil
}
func (d *directCatalog) CheckView(v ViewBinding) error {
	if v.Template == "missing.html" {
		return errors.New("missing")
	}
	return nil
}

type directController struct {
	calls int
	err   error
}

func (h *directController) Update(*Ctx) error      { h.calls++; return h.err }
func (h *directController) List(*Ctx) (any, error) { h.calls++; return "private-data", h.err }

func TestDirectHandlersIdentityProtocolAndErrors(t *testing.T) {
	catalog := &directCatalog{declarations: map[string]ViewBinding{
		"GET /shop":       {Template: "shop.html"},
		"GET /shop/panel": {Template: "shop.html", Block: "panel"},
	}}
	h := &directController{}
	r := New(catalog)
	var declared bool
	var protocol Protocol
	var name string
	r.Use(func(c *Ctx) {
		declared, protocol = c.ProtocolDeclared(), c.Protocol
		names := c.HandlerNames()
		name = names[len(names)-1]
		c.Next()
	})
	g := r.Page().Group("/shop")
	g.POST("/save", h.Update)
	g.GET("", h.List)
	g.GET("/panel", h.List)
	g.GET("/view", h.List).Page()
	g.GET("/drawer", h.List).Fragment("drawer.html")
	r.JSON().GET("/data", h.List)
	g.GET("/json", h.List).JSON()
	g.HandleWithProtocol("GET", "/info", ProtocolJSON, h.List)
	if err := r.BindViews(); err != nil {
		t.Fatal(err)
	}
	for _, route := range r.Routes() {
		handler := funcName(h.List)
		if route.Method == "POST" {
			handler = funcName(h.Update)
		}
		if handler != route.Handler {
			t.Fatalf("%s 处理器身份 %s", route.Path, route.Handler)
		}
		rec := serve(r, route.Method, route.Path, nil, "")
		if !declared || protocol != route.Protocol || handler != name || rec.Code != 200 {
			t.Fatalf("%s 早期协议 %v %v %s, status %d", route.Path, declared, protocol, name, rec.Code)
		}
		switch route.Path {
		case "/shop/save":
			if protocol != ProtocolAction || rec.Header().Get("X-UI-Action") != "1" {
				t.Fatal(rec.Body)
			}
		case "/data", "/shop/json", "/shop/info":
			if protocol != ProtocolJSON || !strings.Contains(rec.Body.String(), `"data":"private-data"`) {
				t.Fatal(rec.Body)
			}
		default:
			if catalog.lastData != "private-data" || catalog.lastTemplate != route.View.Template {
				t.Fatalf("%s 视图错误 %+v", route.Path, catalog)
			}
			switch route.Path {
			case "/shop/panel":
				if protocol != ProtocolHTMLFragment || strings.Join(catalog.lastBlocks, ",") != "panel" {
					t.Fatal(route)
				}
			case "/shop/drawer":
				if protocol != ProtocolHTMLFragment || route.View.Template != "drawer.html" {
					t.Fatal(route)
				}
			default:
				if protocol != ProtocolHTMLPage {
					t.Fatal(route)
				}
			}
		}
	}
	h.err = facing.WithStatus(errors.New("private-error"), 409)
	for _, route := range r.Routes() {
		rec := serve(r, route.Method, route.Path, nil, "")
		if rec.Code != 409 || strings.Contains(rec.Body.String(), "private") {
			t.Fatalf("%s %d %s", route.Path, rec.Code, rec.Body.String())
		}
	}
}

func TestDirectBindingAtomicAndFailClosed(t *testing.T) {
	for _, failure := range []string{"missing declaration", "invalid template", "explicit page block", "declared json", "explicit protocol block"} {
		t.Run(failure, func(t *testing.T) {
			d := &directCatalog{declarations: map[string]ViewBinding{"GET /panel": {Template: "page.html", Block: "panel"}}}
			r := New(d)
			h := &directController{}
			first := r.GET("/panel", h.List)
			switch failure {
			case "missing declaration":
				r.Page().GET("/bad", h.List)
			case "invalid template":
				r.GET("/bad", h.List).Page("missing.html")
			case "explicit page block":
				first.Page()
			case "declared json":
				first.JSON()
			case "explicit protocol block":
				d.declarations["GET /bad"] = ViewBinding{Template: "bad.html", Block: "x"}
				r.HandleWithProtocol("GET", "/bad", ProtocolHTMLPage, h.List)
			}
			if err := r.BindViews(); err == nil {
				t.Fatal("无效声明应在启动时拒绝")
			}
			if first.route.view.Template != "" || failure != "explicit page block" && failure != "declared json" && first.route.declared {
				t.Fatal("部分写入")
			}
			if failure != "declared json" {
				rec := serve(r, "GET", "/panel", nil, "")
				if rec.Code != 500 || strings.Contains(rec.Body.String(), "private") || h.calls != 0 {
					t.Fatalf("缺绑定不得调用，%d %s", h.calls, rec.Body)
				}
			}
		})
	}
}

func TestDirectProtocolConflicts(t *testing.T) {
	h := &directController{}
	page := func(c *Ctx) { c.Next() }
	MarkProtocol(page, ProtocolHTMLPage)
	tests := []func(*Router){
		func(r *Router) { r.JSON().POST("/", h.Update) },
		func(r *Router) { r.Stream().POST("/", h.Update) },
		func(r *Router) { r.Fragment().POST("/", h.Update) },
		func(r *Router) { r.POST("/", h.Update).Page() },
		func(r *Router) { r.POST("/", h.Update).JSON() },
		func(r *Router) { r.POST("/", page, h.Update) },
		func(r *Router) { r.HandleWithProtocol("POST", "/", ProtocolJSON, h.Update) },
		func(r *Router) { r.GET("/", h.List).Action() },
		func(r *Router) { r.Stream().GET("/", h.List) },
		func(r *Router) { r.Action().GET("/", h.List) },
		func(r *Router) { r.GET("/", h.List).Page().JSON() },
	}
	for i, register := range tests {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("冲突 %d 未被拒绝", i)
				}
			}()
			register(New(nil))
		}()
	}
}

func TestTemplateDeclarationBeforeRejection(t *testing.T) {
	r := New(&directCatalog{declarations: map[string]ViewBinding{"GET /page": {Template: "page.html"}, "GET /part": {Template: "page.html", Block: "part"}}})
	r.Use(func(c *Ctx) {
		if !c.ProtocolDeclared() {
			t.Fatal("协议未声明")
		}
		c.String(http.StatusForbidden, c.Protocol.String())
		c.Abort()
	})
	h := &directController{}
	r.GET("/page", h.List)
	r.GET("/part", h.List)
	r.Page().POST("/save", h.Update)
	if err := r.BindViews(); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"/page": "html_page", "/part": "html_fragment", "/save": "action"} {
		method := "GET"
		if path == "/save" {
			method = "POST"
		}
		rec := serve(r, method, path, nil, "")
		if rec.Code != 403 || rec.Body.String() != want || h.calls != 0 {
			t.Fatalf("提前拒绝 %s %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestDirectMiddlewareDeclarationsAndExplicitStream(t *testing.T) {
	page := func(c *Ctx) { c.Next() }
	json := func(c *Ctx) { c.Next() }
	MarkProtocol(page, ProtocolHTMLPage)
	MarkProtocol(json, ProtocolJSON)
	r := New(nil)
	h := &directController{}
	g := r.Group("/admin", page)
	g.POST("/save", h.Update)
	g.GET("/data", json, h.List)
	g.GET("/extra", h.List).Use(json)
	g.HandleWithProtocol("GET", "/events", ProtocolStream, func(c *Ctx) Result { return Err(403, "拒绝") })
	for _, info := range r.Routes() {
		rec := serve(r, info.Method, info.Path, nil, "")
		switch info.Path {
		case "/admin/save":
			if info.Protocol != ProtocolAction || rec.Code != 200 {
				t.Fatal(info)
			}
		case "/admin/events":
			if info.Protocol != ProtocolStream || rec.Code != 403 || rec.Body.String() != "拒绝" {
				t.Fatal(info)
			}
		default:
			if info.Protocol != ProtocolJSON || !strings.Contains(rec.Body.String(), "private-data") {
				t.Fatal(info)
			}
		}
	}
}

func TestResultHandlerBlockRequiresFragment(t *testing.T) {
	r := New(&directCatalog{declarations: map[string]ViewBinding{"GET /rows": {Template: "page.html", Block: "rows"}}})
	r.Page().GET("/rows", func(c *Ctx) (Result, error) { return c.Respond(nil, nil) })
	if err := r.BindViews(); err == nil {
		t.Fatal("显式结果不能自动覆盖整页协议")
	}
}

// 未装配视图端口时也必须给浏览器可验证的操作回执。
func TestFallbackActionEnvelope(t *testing.T) {
	for _, code := range []int{200, 409} {
		r := New(nil)
		r.POST("/save", func(c *Ctx) error {
			if code != 200 {
				return facing.WithStatus(errors.New("private"), code)
			}
			return nil
		})
		rec := serve(r, "POST", "/save", nil, "")
		var body map[string]any
		if err := jsonx.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		msg, ok := body["message"].(string)
		if rec.Code != code || rec.Header().Get("X-UI-Action") != "1" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") ||
			len(body) != 2 || body["code"] != float64(code) || !ok || strings.TrimSpace(msg) == "" || strings.Contains(msg, "private") {
			t.Fatalf("%d 回执不符合协议: %v %s", code, rec.Header(), rec.Body)
		}
	}
}

func TestBindViewsIsolatedGroupAndStrictRoot(t *testing.T) {
	r := New(&directCatalog{declarations: map[string]ViewBinding{
		"GET /shop":       {Template: "shop.html"},
		"GET /shop/panel": {Template: "shop.html", Block: "panel"},
		"GET /shopping":   {Template: "other.html"},
	}})
	h := &directController{}
	shop := r.GET("/shop", h.List)
	other := r.GET("/shopping", h.List)
	// 独立测试只挂载了一个入口，渲染器仍持有完整模板目录。
	if err := r.Group("/shop").BindViews(); err != nil {
		t.Fatal(err)
	}
	if shop.route.view.Template != "shop.html" || other.route.view.Template != "" {
		t.Fatal("应仅绑定当前组已挂载的路由")
	}
	if err := r.BindViews(); err == nil || !strings.Contains(err.Error(), "GET /shop/panel") {
		t.Fatalf("根装配应拒绝未注册声明，实际 %v", err)
	}
	missing := r.GET("/shop/unknown", h.List)
	if err := r.Group("/shop").BindViews(); err == nil || !strings.Contains(err.Error(), missing.route.pattern) {
		t.Fatalf("分组装配仍应拒绝已注册但缺少绑定的数据路由，实际 %v", err)
	}
}
