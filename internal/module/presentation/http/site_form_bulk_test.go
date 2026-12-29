package presentationhttp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type siteFormBulkSvcStub struct {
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
			ProjectID:     proj,
			SpamEnabled:   true,
			NotifyEnabled: true,
			ProjectName:   "测试工程",
			Projects:      []presentationcontract.SiteFormProjectOption{{ID: proj, Name: "测试工程"}},
			Keyword:       "hello",
			Rows: []presentationcontract.SiteFormReceipt{
				{ID: 12, NotifyEnabled: true, PagePath: "/contact", Instance: "form-1", Status: "unread", StatusTargets: []string{"read", "handled", "spam"}, Fields: map[string]string{"name": "张三"}},
			},
		},
	}

	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(e)
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	canUpdate := true
	canNotify := true
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "通知恢复"}
		},
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return (method == http.MethodGet && (path == "/admin/pages/form-inbox" || path == "/admin/pages/form-inbox/export")) ||
				(method == http.MethodPost && ((canNotify && path == "/admin/pages/form-inbox/notification-retry") || (canUpdate && path == "/admin/pages/form-inbox/status") || path == "/api/page/delete" || path == "/admin/pages/form-inbox/bulk-delete"))
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	e.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	h := (&Handle{formInbox: stub.FormInbox, bulkUpdateFormSubmissionStatus: stub.BulkUpdateFormSubmissionStatus, bulkDeleteFormSubmissions: stub.BulkDeleteFormSubmissions})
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
		`data-check-all`, `href="/admin/pages/form-inbox/export?`,
		`name="keyword"`, `keyword=hello`, `form="inbox-st-12" name="status" value="spam"`,
		`method="post" action="/admin/pages/form-inbox/status"`,
		`form="inbox-st-12"`, `id="inbox-st-12"`, `name="status" value="read"`,
		`name="status" value="handled"`,
		`method="post" action="/admin/pages/form-inbox/bulk-status"`,
		`method="post" action="/admin/pages/form-inbox/bulk-delete"`, `data-write-include="inbox-bulk-form:ids"`,
		`标记已处理`,
		`批量删除`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("form_inbox 缺少 %q", want)
		}
	}

	stub.inbox.NotifyEnabled, stub.inbox.SpamEnabled = false, false
	closed := httptest.NewRecorder()
	e.ServeHTTP(closed, httptest.NewRequest(http.MethodGet, "/admin/pages/form-inbox?project="+proj, nil))
	if closed.Code != 200 || strings.Contains(closed.Body.String(), "通知投递") || strings.Contains(closed.Body.String(), ">垃圾箱<") {
		t.Fatal("功能关闭时收件箱仍显示通知或垃圾箱")
	}
	stub.inbox.NotifyEnabled, stub.inbox.SpamEnabled = true, true
	stub.inbox.Rows[0].Notification = &presentationcontract.FormNotificationStatus{ID: "22222222-2222-2222-2222-222222222222", SiteID: "33333333-3333-3333-3333-333333333333", State: "unknown", Round: 2, Attempts: 1, CanRetry: true, NeedsReview: true}
	recNotice := httptest.NewRecorder()
	e.ServeHTTP(recNotice, httptest.NewRequest(http.MethodGet, "/admin/pages/form-inbox?project="+proj, nil))
	if recNotice.Code != 200 {
		t.Fatalf("通知恢复表单渲染失败: %d %s", recNotice.Code, recNotice.Body.String())
	}
	for _, want := range []string{`id="inbox-notice-22222222-2222-2222-2222-222222222222-retry"`, `name="round" value="2"`, `name="decision" value="accepted"`, `name="confirmed" value="true"`, `action="/admin/pages/form-inbox/notification-retry"`} {
		if !strings.Contains(recNotice.Body.String(), want) {
			t.Errorf("通知真实恢复表单缺少%s", want)
		}
	}

	// 原生浏览器会丢弃嵌套form起始标签，因此先以HTML词法流直接拒绝嵌套，再核验外部勾选关联。
	tokenizer := html.NewTokenizer(strings.NewReader(recNotice.Body.String()))
	depth := 0
	forms := 0
	checks := 0
	for {
		kind := tokenizer.Next()
		if kind == html.ErrorToken {
			if tokenizer.Err() != io.EOF {
				t.Fatal(tokenizer.Err())
			}
			break
		}
		if kind != html.StartTagToken && kind != html.EndTagToken {
			continue
		}
		token := tokenizer.Token()
		if token.Data == "form" {
			if kind == html.StartTagToken {
				depth++
				forms++
				if depth > 1 {
					t.Fatal("通知恢复form嵌套于批量form")
				}
			} else {
				depth--
			}
		}
		if kind == html.StartTagToken && token.Data == "input" {
			attrs := map[string]string{}
			for _, a := range token.Attr {
				attrs[a.Key] = a.Val
			}
			if attrs["name"] == "ids" && attrs["type"] == "checkbox" {
				checks++
				if attrs["form"] != "inbox-bulk-form" {
					t.Fatal("勾选未通过原生form关联批量表单")
				}
			}
		}
	}
	if depth != 0 || forms < 3 || checks != 1 {
		t.Fatalf("表单结构或原生勾选语义错误: depth=%d forms=%d checks=%d", depth, forms, checks)
	}
	stub.inbox.Status = "spam"
	stub.inbox.Rows[0].IsSpam = true
	stub.inbox.Rows[0].StatusTargets = []string{"restore"}
	stub.inbox.Rows[0].Notification = &presentationcontract.FormNotificationStatus{State: "blocked", FailureKind: "spam_review"}
	recSpam := httptest.NewRecorder()
	e.ServeHTTP(recSpam, httptest.NewRequest(http.MethodGet, "/admin/pages/form-inbox?status=spam&project="+proj, nil))
	spamBody := recSpam.Body.String()
	for _, want := range []string{`form="inbox-st-12" name="status" value="restore"`, `status=spam`, `keyword=hello`, "已停止，需人工核对后重试"} {
		if recSpam.Code != http.StatusOK || !strings.Contains(spamBody, want) {
			t.Errorf("隔离视图遗漏 %q，HTTP %d", want, recSpam.Code)
		}
	}
	if strings.Contains(spamBody, `form="inbox-st-12" name="status" value="handled"`) || strings.Contains(spamBody, "标记已处理") || strings.Contains(spamBody, `action="/admin/pages/form-inbox/notification-retry"`) {
		t.Fatal("隔离视图发出了常规处理或重试操作")
	}
	stub.inbox.Rows[0].Notification.CanRetry = true
	canNotify = false
	recNoNotify := httptest.NewRecorder()
	e.ServeHTTP(recNoNotify, httptest.NewRequest(http.MethodGet, "/admin/pages/form-inbox?project="+proj, nil))
	if strings.Contains(recNoNotify.Body.String(), `action="/admin/pages/form-inbox/notification-retry"`) {
		t.Fatal("查看权限不应授予通知恢复")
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
