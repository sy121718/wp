package mailhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type mailSegmentBulkStub struct {
	mailcontract.MailService
	deletedIDs [][]uint64
	segments   []maildto.SegmentItem
	err        error
}

func (s *mailSegmentBulkStub) ListSegmentsPage(_ context.Context, _ string, page, size int) (*maildto.SegmentListResp, error) {
	return &maildto.SegmentListResp{
		Items:    s.segments,
		Total:    int64(len(s.segments)),
		Page:     page,
		PageSize: size,
	}, nil
}

func (s *mailSegmentBulkStub) DeleteSegments(_ context.Context, req *maildto.DeleteIDsReq) (int64, error) {
	s.deletedIDs = append(s.deletedIDs, req.IDs)
	if s.err != nil {
		return 0, s.err
	}
	return int64(len(req.IDs)), nil
}

func TestMailSegmentsBulkDeleteHandlerAndTemplate(t *testing.T) {
	stub := &mailSegmentBulkStub{
		segments: []maildto.SegmentItem{{ID: 101, Name: "VIP"}},
	}
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Set("button_set", map[string]bool{"mail.segment_delete": true, "mail.segment_save": true})
		c.Next()
	})
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodPost && (path == "/api/mail/segment/save" || path == "/api/mail/segment/delete")
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	h := NewHandle(stub, nil, nil)
	r.GET("/admin/mail/segments", h.MailSegmentsPage).Page(SegmentsPageTemplate)
	if err := r.Group("/admin/mail/segments").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.POST("/admin/mail/segments/bulk-delete", h.MailSegmentsBulkDelete)

	recPage := httptest.NewRecorder()
	r.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/admin/mail/segments", nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("分群列表渲染失败：%d: %s", recPage.Code, recPage.Body.String())
	}
	body := recPage.Body.String()
	for _, want := range []string{
		`data-check-all`,
		`data-bulk-bar`,
		`method="post" action="/admin/mail/segments/bulk-delete"`,
		`name="ids" value="101"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("分群列表页缺少 %q", want)
		}
	}

	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/admin/mail/segments/bulk-delete",
		strings.NewReader(url.Values{"ids": {"101", "102", "101"}}.Encode()))
	reqOK.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("分群批量删除期望 200，实际 %d: %s", recOK.Code, recOK.Body.String())
	}
	if len(stub.deletedIDs) != 1 || len(stub.deletedIDs[0]) != 2 {
		t.Fatalf("分群批量删除参数不匹配：%#v", stub.deletedIDs)
	}

	stub.err = mailenums.Err(mailenums.ErrSegmentNotFound)
	recErr := httptest.NewRecorder()
	reqErr := httptest.NewRequest(http.MethodPost, "/admin/mail/segments/bulk-delete",
		strings.NewReader(url.Values{"ids": {"999"}}.Encode()))
	reqErr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ServeHTTP(recErr, reqErr)
	if recErr.Code < 400 {
		t.Fatalf("不存在分群应失败，实际 %d", recErr.Code)
	}
}
