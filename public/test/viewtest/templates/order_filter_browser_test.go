//go:build uitest

package templates

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/view"
)

func TestPendingOrderFiltersBrowser(t *testing.T) {
	const path = "/admin/orders/pending"
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	tmpl, err := groupDSet(t).GetTemplate("admin/order/order_pending.html")
	if err != nil {
		t.Fatal(err)
	}
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		data := groupDData(view.ViewMap(&orderdto.PendingWorkbenchView{
			SelectedProject: q.Get("project"), Status: q.Get("status"),
		}))
		vars := groupDRenderScope().VarMap()
		vars.Set("canAccess", data["canAccess"])
		vars.Set("resource", data["resource"])
		var out bytes.Buffer
		if err := tmpl.Execute(&out, vars, data); err != nil {
			t.Error(err)
			http.Error(w, "模板错误", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := out.WriteTo(w); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	s := openRound2Browser(t, server.URL)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	wait := func(expr string) { t.Helper(); must(s.WaitFor("Boolean("+expr+")", 5*time.Second)) }
	click := func(sel string) { t.Helper(); must(s.Click(sel, 4*time.Second)) }
	must(s.Do(chromedp.EmulateViewport(375, 812)))
	must(s.Navigate(server.URL + path + "?project=p1"))
	wait("document.querySelector('[data-mobile-filter-toggle]')")
	click("[data-mobile-filter-toggle]")
	wait(`document.querySelector('.mobile-filter-body .wb-seg') &&
        Math.abs(document.querySelector('.mobile-filter-drawer').getBoundingClientRect().bottom - innerHeight) < 1 &&
        [...document.querySelectorAll('.wb-seg-item')].every(el => el.getBoundingClientRect().right<=innerWidth+1)`)
	click(".mobile-filter-body input[name=status][value=shipped] + span")
	wait(`location.search==='?project=p1' && document.querySelector('.mobile-filter-body input[name=status][value=shipped]').checked`)
	click("[data-mobile-filter-apply]")
	const collapsed = `document.querySelector('.filter-card .filter-chip-remove')?.offsetWidth === 0 &&
        document.querySelector('.mobile-filter-shortcuts select')?.value === 'shipped' &&
        document.querySelector('.mobile-filter-count').textContent === '1' &&
        document.querySelector('.filter-card').offsetHeight <= 54 &&
        document.querySelector('.filter-card form[data-auto-filter]')?.offsetHeight === 0`
	wait(`location.search==='?project=p1&status=shipped' && ` + collapsed)
	click("[data-mobile-filter-toggle]")
	wait(`document.querySelector('.mobile-filter-body .filter-chip')?.textContent.includes("已发待完结") &&
        document.querySelector('.filter-summary-clear')?.search==='?project=p1'`)
	const focusRestored = `document.activeElement.matches('[data-mobile-filter-toggle][aria-expanded="false"]') && ` + collapsed
	click(".mobile-filter-body input[name=status][value=pending] + span")
	must(s.Do(chromedp.KeyEvent(kb.Escape)))
	wait(focusRestored)
	click("[data-mobile-filter-toggle]")
	click("[data-mobile-filter-close]")
	wait(focusRestored)
	must(s.Do(chromedp.Focus(chromedp.CSS(".mobile-filter-shortcuts select")), chromedp.KeyEvent(kb.Home)))
	wait(`location.search==='?project=p1' && document.querySelector('.filter-card input[name=status][value=""]:checked') && !document.querySelector('.filter-chip')`)
	assertNoRuntimeIssues(t, s)
}
