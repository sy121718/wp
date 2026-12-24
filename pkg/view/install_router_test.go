package view_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/pkg/facing"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestInstallOnRouterEndToEnd(t *testing.T) {
	mem := jet.NewInMemLoader()
	mem.Set("admin/demo/page.html", `<div>{{.Greeting}}|{{.Title}}|{{.csrf_token}}</div>{{block part()}}<span>{{.Item}}</span>{{end}}`)
	mem.Set("admin/partials/write_success.html", `<div data-success>{{.SuccessFallback}}</div>`)
	mem.Set("admin/errors/page.html", `<html><body><main>{{.Message}}</main></body></html>`)
	mem.Set("admin/errors/failure.html", `<div data-error>{{.Message}}</div>`)

	set := jet.NewSet(mem, jet.InDevelopmentMode())
	viewjet.InjectGlobalsForTest(set)
	render := viewjet.NewJetHTMLRenderWithSet(set)

	// 先确认渲染器本身可用：模板缺失或执行期错误在这里就暴露真实原因，
	// 不会与路由/装配层的失败混在一起。
	if err := render.View(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil),
		http.StatusOK, "admin/demo/page.html",
		map[string]any{"Greeting": "g", "Title": "t", "csrf_token": "c", "Item": "i"}); err != nil {
		t.Fatalf("渲染器自检失败: %v", err)
	}

	r := web.New(render)
	view.InstallOnRouter(r)
	view.SetAdminPort(view.AdminPort{
		CSRFToken: func(*web.Ctx) string { return "tok-123" },
	})
	t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })

	admin := r.Group("/admin").Scene("demo").Page()
	admin.GET("/page", func(c *web.Ctx) (web.Result, error) {
		c.Assign("Greeting", "你好")
		c.Assign("Item", "整页项")
		return c.View("admin/demo/page.html", struct{ Title string }{Title: "首页"}), nil
	})
	admin.GET("/block", func(c *web.Ctx) (web.Result, error) {
		c.Assign("Item", "片段项")
		return c.Block("admin/demo/page.html", "part"), nil
	}).Fragment()
	admin.POST("/save", func(c *web.Ctx) (web.Result, error) {
		return web.Success(), nil
	}).Fragment()
	admin.POST("/fail-fragment", func(c *web.Ctx) (web.Result, error) {
		return nil, facing.WithStatus(facing.NewMessage("demoFail", "保存失败"), http.StatusUnprocessableEntity)
	}).Fragment()
	admin.GET("/fail-page", func(c *web.Ctx) (web.Result, error) {
		return nil, errors.New("raw sql leak")
	})

	api := r.Group("/api").Scene("demo").JSON()
	api.GET("/ok", func(c *web.Ctx) (web.Result, error) {
		return web.OK(map[string]any{"x": 1}), nil
	})
	api.GET("/fail", func(c *web.Ctx) (web.Result, error) {
		return nil, facing.WithStatus(facing.NewMessage("apiFail", "参数无效"), http.StatusBadRequest)
	})

	// 1. Page 视图 + Assign + Struct + CSRF 公共上下文
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/page", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "你好|首页|tok-123") {
		t.Fatalf("Page 渲染失败：code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 2. Block 直出
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/block", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<span>片段项</span>") {
		t.Fatalf("Block 渲染失败：code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 3. web.Success()
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/admin/save", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "data-success") {
		t.Fatalf("Success 渲染失败：code=%d body=%q", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Success 必须设置 no-store，实际 %q", cc)
	}

	// 4. Fragment 失败不带整页壳
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/admin/fail-fragment", nil))
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "<html") || !strings.Contains(rec.Body.String(), "data-error") {
		t.Fatalf("Fragment 失败出口异常：code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 5. Page 内部错误走整页错误模板且不泄漏原文
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/fail-page", nil))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "raw sql leak") || !strings.Contains(rec.Body.String(), "<main>") {
		t.Fatalf("Page 内部错误出口异常：code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 6. JSON 成功与失败
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ok", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"x":1`) {
		t.Fatalf("JSON 成功出口异常：code=%d body=%q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/fail", nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":400`) {
		t.Fatalf("JSON 失败出口异常：code=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestSuccessUsesDeclaredProtocol(t *testing.T) {
	mem := jet.NewInMemLoader()
	mem.Set(view.SuccessTemplate, `<p role="status">操作成功</p>`)
	r := web.New(viewjet.NewJetHTMLRenderWithSet(jet.NewSet(mem)))
	view.InstallOnRouter(r)
	api := r.Group("/api").JSON()
	api.POST("/default", func(*web.Ctx) (web.Result, error) {
		return web.Success(), nil
	})
	custom := func(*web.Ctx) (web.Result, error) {
		return web.SuccessMessage("demoSaved", "已保存%s条", "3"), nil
	}
	api.POST("/message", custom)
	api.POST("/direct", func(c *web.Ctx) {
		view.SuccessMessage(c, "demoSaved", "已保存%s条", "3")
		view.Success(c)
	})
	r.POST("/action", custom).Action()
	for _, tc := range []struct{ path, message, action string }{
		{"/api/default", "操作成功", ""},
		{"/api/message", "已保存3条", ""},
		{"/api/direct", "已保存3条", ""},
		{"/action", "已保存3条", "1"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, nil)
			req.Header.Set("Accept", "text/html")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if tc.action == "" && rec.Header().Get(response.HeaderMessage) != url.PathEscape(tc.message) {
				t.Fatalf("JSON 成功响应缺少取词后的消息头：%v %s", rec.Header(), rec.Body.String())
			}
			var got response.Response
			if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") ||
				rec.Header().Get("X-UI-Action") != tc.action || rec.Header().Get("Cache-Control") != "no-store" ||
				jsonx.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Code != rec.Code || got.Message != tc.message || got.Data != nil {
				t.Fatalf("成功协议错误：%d %v %s", rec.Code, rec.Header(), rec.Body.String())
			}
		})
	}
}
