package mailhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type mailContactSegmentReader struct {
	tagsErr error
}

func (*mailContactSegmentReader) ListContacts(_ context.Context, _ *maildto.ContactFilterReq) (*maildto.ContactListResp, error) {
	return &maildto.ContactListResp{Pagination: pagination.NewPage(0, 1, 50)}, nil
}

func (*mailContactSegmentReader) GetContact(_ context.Context, id uint64) (*maildto.ContactItem, error) {
	return &maildto.ContactItem{ID: id}, nil
}

func (s *mailContactSegmentReader) ListContactTags(context.Context) ([]string, error) {
	return nil, s.tagsErr
}

func (*mailContactSegmentReader) ListSegmentsPage(context.Context, string, int, int) (*maildto.SegmentListResp, error) {
	return &maildto.SegmentListResp{Items: []maildto.SegmentItem{{ID: 3, Name: "VIP"}}, Pagination: pagination.NewPage(51, 2, 50)}, nil
}

func (*mailContactSegmentReader) PreviewSegment(_ context.Context, req *maildto.SegmentPreviewReq) (*maildto.SegmentPreviewResp, error) {
	if string(req.ConditionJSON) != "{}" {
		return nil, mailenums.Err(mailenums.ErrSegmentCondInvalid)
	}
	return &maildto.SegmentPreviewResp{Total: 137}, nil
}

func TestMailContactSegmentViews(t *testing.T) {
	svc := &mailContactSegmentReader{}
	h := &Handle{listContacts: svc.ListContacts, getContact: svc.GetContact, listContactTags: svc.ListContactTags, listSegmentsPage: svc.ListSegmentsPage, previewSegment: svc.PreviewSegment}
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	view.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	group := r.Group("/admin/mail").Scene("mail")
	group.GET("/contacts", h.MailContactsPage).Page("admin/mail/mail_contacts.html").Name("admin.mail.contacts")
	group.GET("/contacts/new", h.MailContactNewPage).Page("admin/mail/mail_contact_new.html")
	group.GET("/contacts/edit", h.MailContactEditPage).Page("admin/mail/mail_contact_edit.html")
	group.GET("/segments", h.MailSegmentsPage).Page("admin/mail/mail_segments.html")
	group.GET("/segments/form", web.NoStore, h.MailSegmentEditDrawer).Fragment("admin/mail/drawers/mail_segment_form.html")
	group.POST("/segment/preview", h.MailSegmentPreview).Fragment("admin/mail/components/mail_segment_preview.html")
	if err := group.BindViews(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, condition string
		status          int
		want            string
		fragment        bool
	}{
		{"/contacts?status=pending&status=subscribed", "", 200, "没有匹配的联系人", false},
		{"/contacts?tags=VIP", "", 200, "没有匹配的联系人", false},
		{"/contacts?tags=%20%2C%20", "", 200, "还没有联系人", false},
		{"/segments?page=999", "", 200, "第 51-51 条", false},
		{"/segment/preview", " {} ", 200, "137", true},
		{"/segment/preview", "bad", 400, "data-ui-error", true},
		{"/segments/form?id=bad", "", 400, "data-ui-error", true},
	} {
		method := http.MethodGet
		if tc.condition != "" {
			method = http.MethodPost
		}
		req := httptest.NewRequest(method, "/admin/mail"+tc.path, strings.NewReader(url.Values{"condition_json": {tc.condition}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != tc.status || !strings.Contains(body, tc.want) || strings.Contains(body, "<html") == tc.fragment {
			t.Errorf("%s 预期 %d %q，实际 %d %s", tc.path, tc.status, tc.want, rec.Code, body)
		}
	}
	svc.tagsErr = errors.New("secret tag database failure")
	for _, path := range []string{"/contacts", "/contacts/new", "/contacts/edit?id=3"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/mail"+path, nil))
		body := rec.Body.String()
		if rec.Code != http.StatusInternalServerError || !strings.Contains(body, "data-ui-error") || strings.Contains(body, svc.tagsErr.Error()) {
			t.Errorf("%s 标签读取失败应走共享错误出口，实际 %d %s", path, rec.Code, body)
		}
	}
}
