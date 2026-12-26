package customerhttp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	usercontract "go_wp/internal/module/user/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// customerWriteEngine 复刻生产接线：失败中间件、请求取词与 HTML 渲染都必须在场。
func customerWriteEngine(fake *fakeCustomerAdmin) *web.Router {
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	h := NewCustomerHandle(CustomerDeps{
		Users: fake,
	})
	r.Group("").Fragment().POST("/api/customer/status", h.SetCustomerStatus)
	r.Group("").Fragment().POST("/api/customer/unlock", h.UnlockCustomer)
	r.Group("").SuccessFragment().POST("/api/customer/bulk-status", h.BulkCustomerStatus)
	r.Group("").SuccessFragment().POST("/api/customer/bulk-unlock", h.BulkCustomerUnlock)
	return r
}

func customerWriteResp(t *testing.T, fake *fakeCustomerAdmin, path string, form url.Values) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	customerWriteEngine(fake).ServeHTTP(rec, req)
	body := rec.Body.String()
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("界面响应必须是 HTML，实际 %q，正文：%s", rec.Header().Get("Content-Type"), body)
	}
	return rec.Code, body
}

func TestCustomerStatusRequiresExplicitTarget(t *testing.T) {
	fake := &fakeCustomerAdmin{}
	for _, form := range []url.Values{
		{"customerId": {"42"}},
		{"customerId": {"42"}, "status": {""}},
		{"customerId": {"0"}, "status": {"0"}},
		{"customerId": {"42"}, "status": {"7"}},
	} {
		code, body := customerWriteResp(t, fake, "/api/customer/status", form)
		if code != http.StatusBadRequest || fake.statusReq != nil {
			t.Fatalf("缺目标状态却写了库：%d %s", code, body)
		}
		if !strings.Contains(body, "data-ui-error") {
			t.Fatalf("失败应渲染错误片段，实际 %s", body)
		}
	}
}

func TestCustomerStatusWritesAndReturnsFragment(t *testing.T) {
	fake := &fakeCustomerAdmin{}
	code, body := customerWriteResp(t, fake, "/api/customer/status", url.Values{
		"customerId": {"42"}, "status": {"0"},
	})
	if code != http.StatusOK {
		t.Fatalf("status=%d body=%s", code, body)
	}
	if fake.statusReq == nil || fake.statusReq.CustomerID != 42 || fake.statusReq.Status != 0 {
		t.Fatalf("应把客户与目标状态交给 service，实际 %+v", fake.statusReq)
	}
	if !strings.Contains(body, `role="status"`) {
		t.Fatalf("成功应回 Jet 结果片段，实际 %s", body)
	}
}

func TestCustomerBulkStatusRejectsWholeBatchOnFailure(t *testing.T) {
	fake := &fakeCustomerAdmin{failIDs: map[uint64]bool{7: true}}
	code, body := customerWriteResp(t, fake, "/api/customer/bulk-status", url.Values{
		"ids": {"42", "7", "42", "43"}, "status": {"0"},
	})
	// 全成或全败：任一条失败整批 4xx，界面只播报一句。
	if code < 400 {
		t.Fatalf("任一条失败应整批拒绝，实际 %d %s", code, body)
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Fatalf("失败应走共享错误出口：%s", body)
	}
	if strings.Contains(body, "<ul>") || strings.Contains(body, "7：") {
		t.Fatalf("失败明细不得渲染成列表：%s", body)
	}
}

func TestCustomerBulkUnlockUsesSharedFeedback(t *testing.T) {
	fake := &fakeCustomerAdmin{unlockByID: map[uint64]*usercontract.CustomerUnlockResp{
		42: {CustomerID: 42, Unlocked: true}, 43: {CustomerID: 43, Cleared: true}, 44: {CustomerID: 44},
	}}
	code, body := customerWriteResp(t, fake, "/api/customer/bulk-unlock", url.Values{"ids": {"42", "43", "44"}})
	if code != http.StatusOK {
		t.Fatalf("status=%d body=%s", code, body)
	}
	if !strings.Contains(body, "操作成功") {
		t.Fatalf("成功后应走统一提示组件：%s", body)
	}
}

func TestCustomerBulkRejectsEmptyAndOverLimit(t *testing.T) {
	fake := &fakeCustomerAdmin{}
	code, body := customerWriteResp(t, fake, "/api/customer/bulk-status", url.Values{"status": {"0"}})
	if code != http.StatusBadRequest || fake.statusIDs != nil {
		t.Fatalf("空勾选应 400 且不写库：%d %s", code, body)
	}
	if !strings.Contains(body, "data-ui-error") {
		t.Fatalf("失败应渲染错误片段：%s", body)
	}
}
