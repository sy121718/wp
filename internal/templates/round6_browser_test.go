//go:build uitest

package templates

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"go_wp/pkg/test/browser"
	jet "go_wp/pkg/view/engine"
)

func TestRound6NestedTabsDoNotPrefetchHiddenChildWidgetBrowser(t *testing.T) {
	var parentDirectReqs atomic.Int32
	var childActiveReqs atomic.Int32
	var childHiddenReqs atomic.Int32
	set := round5WidgetSet(t)

	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("/nested", func(w http.ResponseWriter, r *http.Request) {
		tpl, err := set.Parse("r6_nested_tabs", `{{import "admin/partials/tabs_shell.html"}}{{import "admin/partials/widget_shell.html"}}<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/static/css/ui.min.css"><script defer src="/static/js/ui/admin-ui.bundle.min.js"></script></head><body><main class="admin-content">{{yield tabsOpen()}}{{yield tabListOpen()}}{{yield tabButton(panel="p-home", label="首页", active=true)}}{{yield tabButton(panel="p-outer", label="外层页签")}}{{yield tabListClose()}}{{yield tabPanelOpen(panel="p-home", active=true)}}<p id="home-ok">HOME</p>{{yield tabPanelClose()}}{{yield tabPanelOpen(panel="p-outer")}}{{yield widgetSlot(id="w-parent", src="/frag/parent", trigger="tab", swap="innerHTML", lines=2)}}{{yield tabsOpen()}}{{yield tabListOpen()}}{{yield tabButton(panel="c-default", label="子默认", active=true)}}{{yield tabButton(panel="c-hidden", label="子隐藏")}}{{yield tabListClose()}}{{yield tabPanelOpen(panel="c-default", active=true)}}{{yield widgetSlot(id="w-child-active", src="/frag/child-active", trigger="tab", swap="innerHTML", lines=2)}}{{yield tabPanelClose()}}{{yield tabPanelOpen(panel="c-hidden")}}{{yield widgetSlot(id="w-child-hidden", src="/frag/child-hidden", trigger="tab", swap="innerHTML", lines=2)}}{{yield tabPanelClose()}}{{yield tabsClose()}}{{yield tabPanelClose()}}{{yield tabsClose()}}</main></body></html>`)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		vars := make(jet.VarMap)
		vars.Set("t", func(k, fb string) string { return fb })
		vars.Set("canAccess", func(raw string, method ...string) bool { return true })
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tpl.Execute(w, vars, nil); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	mux.HandleFunc("/frag/parent", func(w http.ResponseWriter, r *http.Request) {
		n := parentDirectReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<p class="ok-parent">PARENT#%d</p>`, n)
	})
	mux.HandleFunc("/frag/child-active", func(w http.ResponseWriter, r *http.Request) {
		n := childActiveReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<p class="ok-child-active">CHILD_ACTIVE#%d</p>`, n)
	})
	mux.HandleFunc("/frag/child-hidden", func(w http.ResponseWriter, r *http.Request) {
		n := childHiddenReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<p class="ok-child-hidden">CHILD_HIDDEN#%d</p>`, n)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/nested"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('home-ok')?.textContent === 'HOME'`, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(250 * time.Millisecond)

	// 初始态：所有非默认页签内的组件（含嵌套子页签）请求数必须全为 0。
	if parentDirectReqs.Load() != 0 || childActiveReqs.Load() != 0 || childHiddenReqs.Load() != 0 {
		t.Fatalf("首屏不应预取非默认页签组件: parent=%d active=%d hidden=%d",
			parentDirectReqs.Load(), childActiveReqs.Load(), childHiddenReqs.Load())
	}

	// 激活外层页签：外层直属组件与嵌套「子默认」可见组件各加载 1 次；嵌套「子隐藏」绝不能预取！
	if err := s.Click(`[role="tab"][aria-controls="p-outer"]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('.ok-parent')?.textContent === 'PARENT#1' && document.querySelector('.ok-child-active')?.textContent === 'CHILD_ACTIVE#1'`, 5*time.Second); err != nil {
		html, _ := browser.Eval[string](s, `document.body.innerHTML`)
		t.Fatalf("激活外层页签后可见组件未加载: %v; html=%s", err, html)
	}
	_ = s.Sleep(250 * time.Millisecond)
	if childHiddenReqs.Load() != 0 {
		t.Fatalf("激活父页签时不得预取仍隐藏的嵌套子页签组件: hiddenReqs=%d", childHiddenReqs.Load())
	}

	// 激活嵌套「子隐藏」页签：仅加载 1 次。
	if err := s.Click(`[role="tab"][aria-controls="c-hidden"]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('.ok-child-hidden')?.textContent === 'CHILD_HIDDEN#1'`, 5*time.Second); err != nil {
		t.Fatalf("激活子隐藏页签后组件未加载: %v", err)
	}

	// 子组的键盘导航不能跨到父组，也不能重新加载已访问的子页签。
	if err := s.Do(chromedp.Focus(chromedp.CSS("#c-hidden-tab")), chromedp.KeyEvent(kb.ArrowLeft)); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.activeElement.id === 'c-default-tab' && !document.querySelector('#c-default').hidden && document.querySelector('#c-hidden').hidden && !document.querySelector('#p-outer').hidden`, 3*time.Second); err != nil {
		t.Fatalf("键盘切换子页签影响了父组或焦点未回到子默认页签: %v", err)
	}

	// 切走再切回外层页签：已加载组件不重复首载。
	if err := s.Click(`[role="tab"][aria-controls="p-home"]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.Click(`[role="tab"][aria-controls="p-outer"]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(200 * time.Millisecond)
	if parentDirectReqs.Load() != 1 || childActiveReqs.Load() != 1 || childHiddenReqs.Load() != 1 {
		t.Fatalf("重复切换页签不应重复首载: parent=%d active=%d hidden=%d",
			parentDirectReqs.Load(), childActiveReqs.Load(), childHiddenReqs.Load())
	}
	if err := s.Do(chromedp.Focus(chromedp.CSS("#p-outer-tab")), chromedp.KeyEvent(kb.ArrowLeft)); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.activeElement.id === 'p-home-tab' && document.querySelector('#p-outer').hidden`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.Do(chromedp.KeyEvent(kb.ArrowRight)); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.activeElement.id === 'p-outer-tab' && !document.querySelector('#p-outer').hidden && !document.querySelector('#c-default').hidden && document.querySelector('#c-hidden').hidden`, 3*time.Second); err != nil {
		t.Fatalf("切换父组后未保留子组选择: %v", err)
	}
	assertNoRuntimeIssues(t, s)
}
