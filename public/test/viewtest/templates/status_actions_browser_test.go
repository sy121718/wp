//go:build uitest

package templates

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/test/browser"
)

func TestStatusActionsFormDataBrowser(t *testing.T) {
	pages := statusActionPages(t, true)
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	for path, content := range pages {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, content)
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := openRound2Browser(t, srv.URL)
	for _, page := range []struct {
		path, prefix string
		targets      map[string]string
	}{
		{"/admin/products", "product-st-", map[string]string{"draft": "published", "archived": "published", "published": "archived"}},
		{"/admin/mail/automation", "automation-status-", map[string]string{"1": "active", "2": "active", "3": "paused"}},
	} {
		if err := s.Navigate(srv.URL + page.path); err != nil {
			t.Fatal(err)
		}
		for id, target := range page.targets {
			got, err := browser.Eval[[]string](s, fmt.Sprintf(`(() => {
    const button = document.querySelector('button[form="%s"]');
    const fields = new FormData(button.form, button);
    return [fields.get('id'), fields.get('status'), button.textContent.trim(), button.dataset.confirm || ''];
   })()`, page.prefix+id))
			if err != nil {
				t.Fatal(err)
			}
			label := map[string]string{"published": "上架", "archived": "下架", "active": "启用", "paused": "暂停"}[target]
			if len(got) != 4 || got[0] != id || got[1] != target || got[2] != label || (page.prefix == "product-st-" && !strings.Contains(got[3], label)) {
				t.Fatalf("%s%s 目标 %s，实际 %v", page.prefix, id, target, got)
			}
		}
	}
}
