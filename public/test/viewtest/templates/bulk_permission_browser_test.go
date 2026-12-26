//go:build uitest

package templates

import (
	"fmt"
	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/test/browser"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestBulkPermissionAndFormOwnershipBrowser(t *testing.T) {
	articles := articleBulkData()
	articles["canAccess"] = func(path string, _ ...string) bool { return path == "/api/presentation/create" }
	contacts := map[string]any{"Contacts": []maildto.ContactItem{{ID: 11, Email: "qa@example.invalid", Status: "subscribed"}}, "TagOptions": []string{}, "canAccess": func(string, ...string) bool { return true }}
	pages := map[string]string{
		"/articles": renderAdminEmptyProbe(t, "admin/content/articles", articles),
		"/contacts": renderAdminEmptyProbe(t, "admin/mail/mail_contacts", contacts),
	}
	type submission struct {
		path string
		body url.Values
	}
	posts := make(chan submission, 4)
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	for path := range pages {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, pages[r.URL.Path])
		})
	}
	for _, prefix := range []string{"/admin/", "/api/"} {
		mux.HandleFunc("POST "+prefix, func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			posts <- submission{r.URL.Path, r.PostForm}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(422)
			fmt.Fprint(w, "<p>测试保留当前页</p>")
		})
	}
	server := httptest.NewServer(mux)
	defer server.Close()
	s := openRound2Browser(t, server.URL)
	for _, tc := range []struct{ page, form, path, want string }{
		{"/articles", "articles-bulk-publish", "/admin/articles/bulk-publish", "ids=a1&projectId=p1"},
		{"/contacts", "contacts-tag", "/api/mail/contact/tag", "add=vip&ids=11&remove="},
		{"/contacts", "contacts-delete", "/api/mail/contact/delete", "ids=11"},
		{"/contacts", "contacts-status", "/admin/mail/contacts/bulk-status", "ids=11&status=pending"},
	} {
		t.Run(tc.form, func(t *testing.T) {
			if err := s.Navigate(server.URL + tc.page); err != nil {
				t.Fatal(err)
			}
			if _, err := browser.Eval[string](s, fmt.Sprintf(`(()=>{
 document.querySelector('[data-check-all]').click();
 const id=%q;
 if(id.startsWith('contacts')) document.querySelector('input[form="contacts-tag"][name="add"]').value='vip';
 if(id==='contacts-status')document.querySelector('select[form="contacts-status"]').value='pending';
 document.querySelector('button[form="'+id+'"]').click();return '';
 })()`, tc.form)); err != nil {
				t.Fatal(err)
			}
			if err := s.Click(".wb-confirm-ok", 3*time.Second); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-posts:
				got.body.Del("csrf_token")
				if got.path != tc.path || got.body.Encode() != tc.want {
					t.Errorf("提交 %s %s，预期 %s %s", got.path, got.body.Encode(), tc.path, tc.want)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("未发出批量提交")
			}
		})
	}
}
