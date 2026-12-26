package orderhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

func TestVisitorOrderGuardRequiresVisitorSession(t *testing.T) {
	for _, tc := range []struct {
		name    string
		admin   int64
		visitor uint64
		want    int
	}{
		{"未登录", 0, 0, 401}, {"仅后台登录", 42, 0, 401}, {"访客登录", 0, 71, 200}, {"独立双身份", 42, 71, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := web.New(nil)
			view.InstallOnRouter(r)
			called := false
			r.JSON().GET("/orders", RequireVisitorOrderUser(), func(c *web.Ctx) (any, error) {
				called = true
				if id := actor.VisitorID(c.Request().Context()); id != 71 {
					t.Fatalf("访客身份错误 %d", id)
				}
				return "ok", nil
			})
			req := httptest.NewRequest(http.MethodGet, "/orders?userId=71", nil)
			if tc.admin != 0 {
				req = req.WithContext(actor.WithActor(req.Context(), actor.Actor{ID: tc.admin}))
			}
			if tc.visitor != 0 {
				req = req.WithContext(actor.WithVisitorID(req.Context(), tc.visitor))
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.want || called != (tc.want == 200) || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("身份守卫状态 %d，处理器调用 %t，响应 %s", rec.Code, called, rec.Body.String())
			}
		})
	}
}
