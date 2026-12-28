package mailhttp

import (
	"go_wp/internal/templates"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMailAccountTestDrawerRequiresSendPermission(t *testing.T) {
	r := web.New(templates.NewJetHTMLRender("", false))
	view.InstallOnRouter(r)
	setupMailPages(r.Group("/admin"), &mailPageRegisterStub{})
	for method, path := range map[string]string{"GET": "/admin/mail/account/test-form", "POST": "/admin/mail/account/test"} {
		target, ok := r.RouteMeta(method, path, mw.RouteAuthzMetaKey)
		if !ok || target != (mw.AuthzTarget{Obj: "/api/mail/account/test", Act: http.MethodPost}) {
			t.Fatalf("%s %s 未复用测试发送权限：%+v", method, path, target)
		}
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/mail/account/test-form?id=11", nil))
	if rec.Code != 401 || !strings.Contains(rec.Body.String(), "data-ui-error") || strings.Contains(rec.Body.String(), "<form") {
		t.Fatalf("未授权请求必须拒绝并返回局部错误：%d %.240s", rec.Code, rec.Body.String())
	}
}
