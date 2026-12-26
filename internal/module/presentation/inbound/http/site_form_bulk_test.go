package presentationhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type siteFormBulkSvcStub struct {
	presentationcontract.PresentationService
	lastStatusReq *presentationdto.SiteFormInboxBulkStatusFormReq
	lastDeleteReq *presentationdto.SiteFormInboxBulkDeleteFormReq
	inbox         *presentationcontract.SiteFormInbox
}

func (s *siteFormBulkSvcStub) FormInbox(context.Context, *presentationdto.SiteFormInboxQuery) (*presentationcontract.SiteFormInbox, error) {
	return s.inbox, nil
}

func (s *siteFormBulkSvcStub) BulkUpdateFormSubmissionStatus(_ context.Context, req *presentationdto.SiteFormInboxBulkStatusFormReq) error {
	if len(req.IDs) == 0 {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	s.lastStatusReq = req
	return nil
}

func (s *siteFormBulkSvcStub) BulkDeleteFormSubmissions(_ context.Context, req *presentationdto.SiteFormInboxBulkDeleteFormReq) error {
	if len(req.IDs) == 0 {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	s.lastDeleteReq = req
	return nil
}

func TestFormInboxBulkHandlersAndTemplate(t *testing.T) {
	proj := "11111111-1111-1111-1111-111111111111"
	stub := &siteFormBulkSvcStub{
		inbox: &presentationcontract.SiteFormInbox{
			ProjectID:   proj,
			ProjectName: "测试工程",
			Rows: []presentationcontract.SiteFormReceipt{
				{ID: 12, PagePath: "/contact", Instance: "form-1", Status: "unread", StatusTargets: []string{"read", "handled"}, Fields: map[string]string{"name": "张三"}},
			},
		},
	}

	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(e)
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	canUpdate := true
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return (method == http.MethodGet && (path == "/admin/pages/form-inbox" || path == "/api/page/form-inbox/export")) ||
				(method == http.MethodPost && ((canUpdate && path == "/admin/pages/form-inbox/status") || path == "/api/page/delete"))
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	e.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	h := NewHandle(stub)
	e.GET("/admin/pages/form-inbox", web.NoStore, h.FormInbox).Page("admin/page/form_inbox.html")
	if err := e.Group("/admin/pages/form-inbox").BindViews(); err != nil {
		t.Fatal(err)
	}
	g := e.Group("").Fragment()
	g.SuccessFragment().POST("/admin/pages/form-inbox/bulk-status", h.FormInboxBulkStatus).OnSuccess("formStUpdated", "收件状态已更新")
	g.SuccessFragment().POST("/admin/pages/form-inbox/bulk-delete", h.FormInboxBulkDelete).OnSuccess("MsgDeleteOk", "已删除")

	recPage := httptest.NewRecorder()
	e.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/admin/pages/form-inbox?project="+proj, nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("列表渲染状态 %d: %s", recPage.Code, recPage.Body.String())
	}
	body := recPage.Body.String()
	for _, want := range []string{
		`data-check-all`,
		`method="post" action="/admin/pages/form-inbox/status"`,
		`form="inbox-st-12-read"`, `id="inbox-st-12-read"`, `name="status" value="read"`,
		`form="inbox-st-12-handled"`, `id="inbox-st-12-handled"`, `name="status" value="handled"`,
		`method="post" action="/admin/pages/form-inbox/bulk-status"`,
		`method="post" action="/admin/pages/form-inbox/bulk-delete"`, `data-write-include="inbox-bulk-form:ids"`,
		`标记已处理`,
		`批量删除`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("form_inbox 缺少 %q", want)
		}
	}

	canUpdate = false
	recReadOnly := httptest.NewRecorder()
	e.ServeHTTP(recReadOnly, httptest.NewRequest(http.MethodGet, "/admin/pages/form-inbox?project="+proj, nil))
	body = recReadOnly.Body.String()
	if recReadOnly.Code != http.StatusOK || !strings.Contains(body, `method="post" action="/admin/pages/form-inbox/bulk-delete"`) || strings.Contains(body, `method="post" action="/admin/pages/form-inbox/status"`) || strings.Contains(body, `method="post" action="/admin/pages/form-inbox/bulk-status"`) {
		t.Fatal("收件查看、导出及删除权限不应授予状态更新")
	}
	canUpdate = true
	post := func(path string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	recSt := post("/admin/pages/form-inbox/bulk-status", url.Values{"projectId": {proj}, "ids": {"12", "13"}, "status": {"handled"}})
	if recSt.Code != http.StatusOK || stub.lastStatusReq == nil || stub.lastStatusReq.Status != "handled" || len(stub.lastStatusReq.IDs) != 2 {
		t.Fatalf("批量改状态失败: code=%d req=%+v body=%s", recSt.Code, stub.lastStatusReq, recSt.Body.String())
	}

	recDel := post("/admin/pages/form-inbox/bulk-delete", url.Values{"projectId": {proj}, "ids": {"12"}})
	if recDel.Code != http.StatusOK || stub.lastDeleteReq == nil || len(stub.lastDeleteReq.IDs) != 1 {
		t.Fatalf("批量删除失败: code=%d req=%+v body=%s", recDel.Code, stub.lastDeleteReq, recDel.Body.String())
	}
}
