package view

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/web"
)

// 不安装渲染器。错误协议只取决于路由声明，不能根据路径或请求头判断。
func TestOpenAPIErrorProtocolFromMetadata(t *testing.T) {
	type req struct {
		Name string `json:"name" binding:"required"`
	}
	bind := func(c *web.Ctx) (any, error) { return binding.JSON[req](c) }
	r := web.New(nil)
	InstallOnRouter(r)
	r.JSON().POST("/declared", bind).OpenAPI(web.APIMeta{Domain: "demo"})
	r.JSON().POST("/api/v1/ordinary", bind)
	r.Group("", MachineErrors).JSON().POST("/admin/action", bind)
	if len(r.APIEntries()) != 1 {
		t.Fatal("后台操作不能加入开放接口发现目录")
	}
	r.JSON().POST("/unknown", func(*web.Ctx) (any, error) { return nil, errors.New("private driver diagnostic") }).OpenAPI(web.APIMeta{Domain: "demo"})
	r.JSON().POST("/reject", func(c *web.Ctx) { FailScene(c, "demo", enums.AuthError(enums.ErrPermissionDenied)); c.Abort() }, bind).OpenAPI(web.APIMeta{Domain: "demo"})
	for _, tc := range []struct {
		path, body, key string
		status          int
		fields          bool
	}{
		{"/declared", "{}", enums.ErrInvalidParams, 400, true},
		{"/declared", "{", enums.ErrInvalidParams, 400, false},
		{"/api/v1/ordinary", "{}", "", 400, false},
		{"/admin/action", "{}", enums.ErrInvalidParams, 400, true},
		{"/unknown", "{}", "uiInternalErr", 500, false},
		{"/reject", "{}", enums.ErrPermissionDenied, 403, false},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/html")
		r.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != tc.status || strings.Contains(body, "private") || strings.Contains(body, `"field":"Name"`) != tc.fields || strings.Contains(body, `"errorKey"`) != (tc.key != "") || tc.key != "" && !strings.Contains(body, `"errorKey":"`+tc.key+`"`) {
			t.Errorf("%s HTTP %d %s", tc.path, rec.Code, body)
		}
	}
}
