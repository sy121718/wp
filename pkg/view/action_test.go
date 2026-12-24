package view_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestActionProtocol(t *testing.T) {
	defer i18n.InjectForTest(nil, nil)
	i18n.InjectForTest(map[string]map[string]string{
		"httpConflict":   {"en-US": "Conflict"},
		"sysErrTooLarge": {"en-US": "Too large"},
		"uiOpSuccess":    {"en-US": "Saved"},
		"sysErrBadParam": {"en-US": "Invalid input"},
		"sysErrNoPerm":   {"en-US": "Permission denied"},
		"ErrExample":     {"en-US": "Invalid %s"},
	}, nil)
	r := web.New(nil)
	view.InstallOnRouter(r)
	group := r.Group("/admin").Action()
	group.POST("/done", func(c *web.Ctx) (web.Result, error) { return web.Done(nil) })
	group.POST("/message", func(c *web.Ctx) (web.Result, error) { return web.SuccessMessage("custom", "Saved %s", "A|B"), nil })
	group.POST("/unknown", func(c *web.Ctx) (web.Result, error) { return web.SuccessMessage("notInWords", ""), nil })
	group.POST("/missing", func(c *web.Ctx) (web.Result, error) {
		return web.Done(facing.WithStatus(facing.New("ErrMissing"), 409))
	})
	group.POST("/misuse", func(c *web.Ctx) (web.Result, error) { return web.Err(200, "private"), nil })
	group.POST("/limit", middleware.RequestBodyLimitMiddleware(4, 4), func(c *web.Ctx) (web.Result, error) { t.Fatal("请求超限后不应进入处理器"); return nil, nil })
	group.POST("/private", func(c *web.Ctx) (web.Result, error) { return nil, errors.New("SQL private") })
	group.POST("/bad", func(c *web.Ctx) (web.Result, error) { return web.OK("private"), nil })
	group.POST("/blocked", func(c *web.Ctx) (web.Result, error) {
		err := facing.WithStatus(facing.New("ErrExample|alpha"), 409)
		err = facing.WithFields(err, map[string]facing.Msg{"name": {Fallback: "Duplicate {n}", Named: map[string]string{"n": "Beta"}}})
		return web.Done(facing.WithBlockedItems(err, []facing.BlockedItem{{ID: "1", Name: "A", ReasonKey: "ErrExample|beta"}}))
	})
	type input struct {
		Name  string `form:"userName" json:"name" binding:"required"`
		Count int    `form:"count" json:"count" binding:"gte=1"`
	}
	group.POST("/form", func(c *web.Ctx) (web.Result, error) { _, err := binding.Form[input](c); return web.Done(err) })
	group.POST("/json", func(c *web.Ctx) (web.Result, error) { _, err := binding.JSON[input](c); return web.Done(err) })
	r.JSON().POST("/early", func(c *web.Ctx) { view.FailStatus(c, 403, "auth", errors.New("private")); c.Abort() }, func(c *web.Ctx) (web.Result, error) { t.Fatal("提前拒绝后不得调用控制器"); return nil, nil }).Action()
	r.JSON().POST("/ordinary", func(c *web.Ctx) (web.Result, error) { return web.OK("normal"), nil })
	for _, tc := range []struct {
		path, body string
		status     int
		want       string
	}{
		{"/admin/unknown", "", 200, "Saved"},
		{"/admin/missing", "", 409, "Conflict"},
		{"/admin/misuse", "", 500, ""},
		{"/admin/limit", "private", 413, "Too large"},
		{"/admin/done", "", 200, "Saved"}, {"/admin/message", "", 200, "Saved A|B"},
		{"/admin/private", "", 500, ""}, {"/admin/bad", "", 500, ""},
		{"/early", "", 403, "Permission denied"}, {"/admin/blocked", "", 409, "Invalid alpha"},
		{"/admin/form", "", 400, "Invalid input"}, {"/admin/form", "count=private", 400, "Invalid input"},
		{"/admin/json", "{}", 400, "Invalid input"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tc.path+"?lang=en-US", strings.NewReader(tc.body))
			req.Header.Set("Accept", "text/html")
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if tc.path == "/admin/json" {
				req.Header.Set("Content-Type", "application/json")
			}
			r.ServeHTTP(rec, req)
			var out struct {
				Code    int
				Message string
				Data    map[string]any
			}
			if err := jsonx.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != tc.status || out.Code != rec.Code || out.Message == "" || tc.want != "" && out.Message != tc.want || rec.Header().Get("X-UI-Action") != "1" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "private") {
				t.Fatalf("响应错误 %d %v %s, %v", rec.Code, rec.Header(), rec.Body.String(), err)
			}
			for k := range out.Data {
				if k != "items" && k != "fields" {
					t.Fatal(k)
				}
			}
			switch tc.path {
			case "/admin/blocked":
				if !strings.Contains(rec.Body.String(), `"items":[{"id":"1","name":"A","message":"Invalid beta"}]`) || !strings.Contains(rec.Body.String(), `"name":"Duplicate Beta"`) {
					t.Fatal(rec.Body.String())
				}
			case "/admin/form", "/admin/json":
				fields, ok := out.Data["fields"].(map[string]any)
				if !ok || fields["count"] != "Invalid input" || tc.body == "" && fields["userName"] != "Invalid input" || tc.body == "{}" && fields["name"] != "Invalid input" {
					t.Fatal(rec.Body.String())
				}
			default:
				if len(out.Data) > 0 {
					t.Fatal(rec.Body.String())
				}
			}
		})
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/ordinary", nil)
	req.Header.Set("X-UI-Action", "1")
	r.ServeHTTP(rec, req)
	if rec.Header().Get("X-UI-Action") != "" || !strings.Contains(rec.Body.String(), `"data":"normal"`) {
		t.Fatal(rec.Body.String())
	}
}
