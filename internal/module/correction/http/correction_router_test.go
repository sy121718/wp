package correctionhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	correctioncontract "go_wp/internal/module/correction/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type correctionSpy struct {
	correctioncontract.Service
	checked string
	writes  int
}

func (s *correctionSpy) WritePath(docType string) string {
	s.checked = docType
	if docType == "order" {
		return "/api/order/update"
	}
	return ""
}

func (s *correctionSpy) Correct(context.Context, *correctioncontract.CorrectReq) (*correctioncontract.Version, error) {
	s.writes++
	return nil, nil
}

func TestCorrectionApplyRejectsBeforeWrite(t *testing.T) {
	const path = "/admin/corrections/apply"
	enforcer, err := casbin.NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(casbin.InstallEnforcerForTest(enforcer))
	// 已有通用更正入口权限，尚未授权具体单据的写操作。
	if _, err := enforcer.AddPolicy("888", path, http.MethodPost, ""); err != nil {
		t.Fatal(err)
	}
	r := web.New(templates.NewJetHTMLRender("", false))
	view.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Set("user_id", int64(888)); c.Next() })
	svc := &correctionSpy{}
	h := &correctionHandle{svc: svc}
	r.POST(path, mw.CasbinMiddlewareForPath(path), h.Apply)
	for _, tc := range []struct {
		kind   string
		status int
	}{
		{"unknown", http.StatusBadRequest},
		{"order", http.StatusForbidden},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			data := url.Values{"projectId": {"p1"}, "docType": {tc.kind}, "docId": {"42"}, "reason": {"核对备注"}, "fieldKey": {"remark"}, "fieldValue": {"已复核"}}
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(data.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("X-UI-Action") != "1" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || rec.Body.Len() == 0 {
				t.Fatalf("更正拒绝应为 %d Action JSON，实际 %d ct=%q action=%q body=%s", tc.status, rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("X-UI-Action"), rec.Body.String())
			}
			if svc.checked != tc.kind || svc.writes != 0 {
				t.Fatalf("应核对单据类型且不写入，实际检查 %q、写入 %d 次", svc.checked, svc.writes)
			}
		})
	}
}
