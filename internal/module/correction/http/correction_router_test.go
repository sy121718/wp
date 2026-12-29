package correctionhttp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	correctioncontract "go_wp/internal/module/correction/contract"
	correctionservice "go_wp/internal/module/correction/service"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// 任何进入数据层的访问都会触发未实现方法，确保拒绝发生在读写之前。
type blockedDocument struct{ correctioncontract.Document }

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
	svc := correctionservice.NewService(nil)
	svc.Register(correctioncontract.DocSpec{Type: "order", WritePath: "/api/order/update", Document: blockedDocument{}, Fields: map[string]correctioncontract.Field{"remark": {}}})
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
		})
	}
}
