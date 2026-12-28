package mailhttp

import (
	"context"
	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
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

type accountTestRecorder struct {
	mailcontract.MailService
	got *maildto.TestSendReq
}

func (rec *accountTestRecorder) TestSend(_ context.Context, req *maildto.TestSendReq) (*maildto.TestSendResp, error) {
	rec.got = req
	return &maildto.TestSendResp{OK: true}, nil
}

func TestMailAccountTestBinding(t *testing.T) {
	recorder := &accountTestRecorder{}
	handler := NewHandle(recorder, nil, nil)
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.POST("/admin/mail/account/test", handler.MailAccountTest)
	r.POST("/api/mail/account/test", handler.AccountTestSend).JSON()
	for _, path := range []string{"/admin/mail/account/test", "/api/mail/account/test"} {
		for _, form := range []string{"accountId=0&toEmail=dest@example.com", "accountId=22&toEmail=bad", "accountId=22&toEmail=dest@example.com"} {
			recorder.got = nil
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if form == "accountId=22&toEmail=dest@example.com" {
				if rec.Code != 200 || recorder.got == nil || recorder.got.AccountID != 22 || recorder.got.ToEmail != "dest@example.com" {
					t.Fatalf("%s 解析失败 %d %+v", path, rec.Code, recorder.got)
				}
			} else if recorder.got != nil || (rec.Code != 400 && rec.Code != 422) {
				t.Fatalf("%s 未在发送前拒绝错误参数 %s %d", path, form, rec.Code)
			}
		}
	}
}
