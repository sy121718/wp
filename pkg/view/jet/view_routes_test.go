package jet

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func viewRouter(src map[string]string) *web.Router {
	files := fstest.MapFS{}
	names := []string{}
	for name, body := range src {
		files[name] = &fstest.MapFile{Data: []byte(body)}
		names = append(names, name)
	}
	return web.New(NewJetHTMLRenderWithSource(Source{ReleaseLoader: NewFSLoader(files, names)}, false))
}
func viewData(c *web.Ctx) (web.Result, error) { return c.Respond("hello", nil) }
func TestBoundResponses(t *testing.T) {
	r := viewRouter(map[string]string{"admin/index.html": "整页 {{.}}", "shared.html": "{* @route GET /admin/rows block=rows *}\n整页{{block rows()}}局部 {{.}}{{end}}", "drawer.html": "抽屉 {{.}}"})
	g := r.Group("/admin")
	g.GET("/index", viewData).Page()
	g.GET("/rows", viewData).Fragment()
	g.GET("/edit", viewData).Fragment("drawer.html")
	g.GET("/data", viewData).JSON()
	if err := r.BindViews(); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"index": "整页 hello", "rows": "局部 hello", "edit": "抽屉 hello", "data": `"data":"hello"`} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/admin/"+path+"?template=shared.html", nil)
		req.Header.Set("HX-Request", "true")
		r.ServeHTTP(rr, req)
		if rr.Code != 200 || (path != "data" && rr.Body.String() != want) || (path == "data" && !strings.Contains(rr.Body.String(), want)) {
			t.Errorf("%s %d %q", path, rr.Code, rr.Body.String())
		}
	}
	failure := errors.New("service")
	if v, err := new(web.Ctx).Respond("ignored", failure); v != nil || err != failure {
		t.Fatal("错误必须原样传递")
	}
}
func TestBareRouteHeader(t *testing.T) {
	r := viewRouter(map[string]string{
		"bare.html":   "{* @route POST /bare bare *}\n{{.}}",
		"normal.html": "{* @route POST /normal *}\n{{.}}",
	})
	r.SetViewPreparer(func(c *web.Ctx, bare bool, _ web.Data, data any) (int, any) {
		if c.Protocol != web.ProtocolHTMLFragment || bare != (c.Request().URL.Path == "/bare") {
			t.Fatalf("错误的视图准备参数 %v bare=%v", c.Protocol, bare)
		}
		return 200, data
	})
	data := func(*web.Ctx) (any, error) { return "片段", nil }
	r.Page().POST("/bare", data)
	r.Fragment().POST("/normal", data)
	if err := r.BindViews(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/bare", "/normal"} {
		rr := httptest.NewRecorder()
		r.ServeHTTP(rr, httptest.NewRequest("POST", path, nil))
		if rr.Code != 200 || strings.TrimSpace(rr.Body.String()) != "片段" {
			t.Fatalf("%s %d %s", path, rr.Code, rr.Body.String())
		}
	}
}

func TestBadViewBindings(t *testing.T) {
	for _, tc := range []struct {
		name, header string
		register     func(*web.RouteHandle)
	}{
		{"缺失模板", "", func(h *web.RouteHandle) { h.Page() }},
		{"未注册", "{* @route GET /missing *}", nil},
		{"声明冲突", "{* @route GET /a *}", func(h *web.RouteHandle) { h.Page("other.html") }},
		{"重复声明", "{* @route GET /a *}\n{* @route GET /a *}", nil},
		{"非法声明", "{* @route GET *}", nil},
		{"块不存在", "{* @route GET /a block=unknown *}", func(h *web.RouteHandle) { h.Fragment() }},
		{"整页误用块", "{* @route GET /a block=rows *}", func(h *web.RouteHandle) { h.Page() }},
		{"整页误用 bare", "{* @route GET /a bare *}", func(h *web.RouteHandle) { h.Page() }},
		{"bare 与块互斥", "{* @route GET /a bare block=rows *}", func(h *web.RouteHandle) { h.Fragment() }},
		{"未知选项", "{* @route GET /a bare=true *}", func(h *web.RouteHandle) { h.Fragment() }},
		{"协议不匹配", "{* @route GET /a *}", func(h *web.RouteHandle) { h.JSON() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := viewRouter(map[string]string{"good.html": "good", "shared.html": tc.header + "\n{{block rows()}}body{{end}}", "other.html": "x"})
			r.GET("/good", viewData).Page()
			h := r.GET("/a", viewData)
			if tc.register != nil {
				tc.register(h)
			}
			if err := r.BindViews(); err == nil {
				t.Fatal("错误绑定没有被拦截")
			}
			if r.Routes()[0].View.Template != "" {
				t.Fatal("错误时不应部分绑定")
			}
		})
	}
}

type directQuery struct {
	Name string `form:"name" binding:"required"`
}
type directRow struct {
	Name string `json:"name"`
}

type directService struct{ calls int }

func (s *directService) List(_ context.Context, req *directQuery) (*directRow, error) {
	s.calls++
	if req.Name == "missing" {
		return nil, facing.WithStatus(facing.NewMessage("notFound", "未找到"), 404)
	}
	return &directRow{Name: req.Name}, nil
}

func (s *directService) Update(_ context.Context, req *directQuery) error {
	s.calls++
	if req.Name == "conflict" {
		return facing.WithStatus(facing.NewMessage("conflict", "版本冲突"), 409)
	}
	return nil
}

func TestDirectServiceResponses(t *testing.T) {
	r := viewRouter(map[string]string{
		"sample.html": `{* @route GET /demo/list *}
{* @route GET /demo/rows block=rows *}
<main>{{block rows()}}<b>{{.Name}}</b>{{end}}</main>`,
		"edit.html":                 `<label>{{.Name}}</label>`,
		"admin/errors/page.html":    `<main>page-error</main>`,
		"admin/errors/failure.html": `<p>fragment-error</p>`,
	})
	view.InstallOnRouter(r)
	svc := new(directService)
	list := func(c *web.Ctx) (any, error) {
		req, err := binding.Query[directQuery](c)
		if err != nil {
			return nil, err
		}
		return svc.List(c.Request().Context(), req)
	}
	update := func(c *web.Ctx) error {
		req, err := binding.Form[directQuery](c)
		if err != nil {
			return err
		}
		return svc.Update(c.Request().Context(), req)
	}
	guard := func(c *web.Ctx) {
		if c.Request().Header.Get("X-Deny") == "1" {
			view.FailStatus(c, 403, "demo", facing.NewMessage("denied", "无权访问"))
			c.Abort()
		}
	}
	g := r.Group("/demo").Page()
	g.GET("/list", guard, list)
	g.GET("/rows", guard, list)
	g.GET("/edit", guard, list).Fragment("edit.html")
	g.POST("/update", guard, update)
	r.Group("/data").JSON().GET("/list", guard, list)
	if err := r.BindViews(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path, name string
		denied     bool
		status     int
		action     bool
		html       string
	}{
		{"/demo/list", "Alice", false, 200, false, "<main><b>Alice</b></main>"},
		{"/demo/rows", "Alice", false, 200, false, "<b>Alice</b>"},
		{"/demo/edit", "Alice", false, 200, false, "<label>Alice</label>"},
		{"/data/list", "Alice", false, 200, false, ""},
		{"/demo/update", "Alice", false, 200, true, ""},
		{"/demo/list", "missing", false, 404, false, "<main>page-error</main>"},
		{"/demo/rows", "missing", false, 404, false, "<p>fragment-error</p>"},
		{"/data/list", "missing", false, 404, false, ""},
		{"/demo/update", "conflict", false, 409, true, ""},
		{"/demo/update", "", false, 400, true, ""},
		{"/demo/rows", "", false, 400, false, "<p>fragment-error</p>"},
		{"/demo/update", "Alice", true, 403, true, ""},
		{"/demo/list", "Alice", true, 403, false, "<main>page-error</main>"},
		{"/demo/rows", "Alice", true, 403, false, "<p>fragment-error</p>"},
		{"/data/list", "Alice", true, 403, false, ""},
	} {
		t.Run(tc.path+"-"+tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tc.path+"?name="+tc.name, nil)
			if tc.action {
				req = httptest.NewRequest("POST", tc.path+"?name=ignored", strings.NewReader("name="+tc.name))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			req.Header.Set("HX-Request", "true")
			req.Header.Set("Accept", "text/html")
			if tc.html != "" {
				req.Header.Set("Accept", "application/json")
			}
			if tc.denied {
				req.Header.Set("X-Deny", "1")
			}
			wantCalls := svc.calls
			if !tc.denied && tc.name != "" {
				wantCalls++
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status || svc.calls != wantCalls || (rec.Header().Get("X-UI-Action") == "1") != tc.action {
				t.Fatalf("状态 %d，服务调用 %d/%d，响应 %v %s", rec.Code, svc.calls, wantCalls, rec.Header(), rec.Body.String())
			}
			if tc.html != "" {
				if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || strings.TrimSpace(rec.Body.String()) != tc.html {
					t.Fatalf("响应 %s", rec.Body.String())
				}
				return
			}
			var body struct {
				Code    int
				Message string
				Data    *struct {
					Name   string
					Fields map[string]string
				}
			}
			if err := jsonx.Unmarshal(rec.Body.Bytes(), &body); err != nil || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || body.Code != tc.status || body.Message == "" {
				t.Fatalf("响应 %s，错误 %v", rec.Body.String(), err)
			}
			if tc.action && tc.status == 400 {
				if body.Data == nil || body.Data.Fields["name"] == "" || body.Data.Name != "" {
					t.Fatalf("绑定错误应按实际表单字段返回 %s", rec.Body.String())
				}
			} else if tc.action || tc.status != 200 {
				if body.Data != nil {
					t.Fatalf("误返回数据 %s", rec.Body.String())
				}
			} else if body.Data == nil || body.Data.Name != tc.name {
				t.Fatalf("服务结果丢失 %s", rec.Body.String())
			}
		})
	}
}

func TestDirectHandlerRequiresDeclaredSignature(t *testing.T) {
	r := viewRouter(nil)
	defer func() {
		if recover() == nil {
			t.Fatal("不能把任意具体返回类型的函数当作 (any, error) 处理器注册")
		}
	}()
	r.JSON().GET("/rows", func(*web.Ctx) (*directRow, error) { return &directRow{}, nil })
}
