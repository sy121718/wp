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
		if page.path == "/admin/products" {
			got, err := browser.Eval[[]string](s, `Array.from(document.querySelectorAll('button[form="products-bulk-status"]'), b => new FormData(b.form,b).getAll('status').join(','))`)
			if err != nil || strings.Join(got, "/") != "published/archived" {
				t.Fatalf("商品批量状态提交值 %v，错误 %v", got, err)
			}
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

func TestBulkFinishRefreshKeepsSourceBrowser(t *testing.T) {
	content := renderAdminEmptyProbe(t, "admin/order/components/order_bulk_finish_result", map[string]any{"Succeeded": 1, "Failed": []any{map[string]any{"OrderID": 12, "Reason": map[string]any{"Key": "owActiveCase"}}}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, content)
	}))
	defer srv.Close()
	s := openRound2Browser(t, srv.URL)
	for _, path := range []string{"/admin/my/orders", "/admin/orders", "/admin/orders/pending"} {
		url := srv.URL + path + "?project=p1&status=shipped&page=3"
		if err := s.Navigate(url); err != nil {
			t.Fatal(err)
		}
		if err := s.ClickAndWait(`(() => {document.querySelector('section a').click();return 'clicked'})()`, "刷新列表", 0); err != nil {
			t.Fatal(err)
		}
		if got, err := browser.Eval[string](s, "location.href"); err != nil || got != url {
			t.Fatalf("刷新列表应保留来源 %s，实际 %s，错误 %v", url, got, err)
		}
	}
}
