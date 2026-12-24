package mailhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/templates"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestMailCampaignAssignDrawerProtocolAndAuthorization(t *testing.T) {
	r := web.New(templates.NewJetHTMLRender("", false))
	view.InstallOnRouter(r)
	setupMailPages(r.Group("/admin"), &mailPageRegisterStub{})
	const path = "/admin/mail-campaigns/assign-form"
	target, ok := r.RouteMeta(http.MethodGet, path, mw.RouteAuthzMetaKey)
	if !ok || target != (mw.AuthzTarget{Obj: "/admin/mail-campaigns/assign", Act: http.MethodPost}) {
		t.Fatalf("分配抽屉授权目标错误：%+v", target)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"?recordId=81", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusUnauthorized || !strings.Contains(body, "data-ui-error") || strings.Contains(body, "<html") || strings.Contains(body, "<form") {
		t.Fatalf("未登录必须返回局部错误：%d %.280s", rec.Code, body)
	}
}
