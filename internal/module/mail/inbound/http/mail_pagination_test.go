package mailhttp

import (
	"go_wp/internal/templates"
	"go_wp/pkg/pagination"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMailListPaginationFacts(t *testing.T) {
	for _, tc := range []struct {
		path, key, limit string
		total            int64
		size             int
		link             string
	}{
		{"/admin/mail", "account_page", "", 45, 20, "/admin/mail?account_page=2"},
		{"/admin/mail/templates", "page", "", 20, 20, ""},
		{"/admin/mail/templates", "page", "", 0, 20, ""},
		{"/admin/mail/contacts?keyword=vip%40example.com&status=subscribed", "page", "limit", 51, 50, "/admin/mail/contacts?keyword=vip%40example.com&amp;status=subscribed&amp;page=2&amp;limit=50"},
	} {
		rec := httptest.NewRecorder()
		c := webtest.Context(nil, rec)
		c.SetRequest(httptest.NewRequest(http.MethodGet, tc.path, nil))
		text.AttachScope(c)
		pg := pagination.NewPage(tc.total, 1, tc.size)
		renderer := templates.NewJetHTMLRender("../../../../templates", false)
		if err := renderer.View(c.Writer(), c.Request(), http.StatusOK, "admin/partials/pagination.html", ui.NewPagination(pg, tc.path, tc.key, tc.limit)); err != nil {
			t.Fatal(err)
		}
		body := rec.Body.String()
		if tc.link == "" {
			if strings.Contains(body, "<nav") {
				t.Errorf("单页不应出现分页条 %s", body)
			}
		} else if !strings.Contains(body, `href="`+tc.link+`"`) {
			t.Errorf("翻页参数异常 %s", body)
		}
	}
}
