package jet

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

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
