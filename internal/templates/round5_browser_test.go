//go:build uitest

package templates

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	userdto "go_wp/internal/module/user/dto"
	"go_wp/pkg/test/browser"
	jet "go_wp/pkg/view/engine"

	"github.com/chromedp/chromedp"
)

func round5WidgetSet(t *testing.T) *jet.Set {
	t.Helper()
	return groupDSet(t)
}

func TestRound5OuterHTMLLinkageAndRetryBrowser(t *testing.T) {
	var reqs atomic.Int32
	var failNext atomic.Bool
	set := round5WidgetSet(t)

	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		// 使用真实 widget_shell.html 的 widgetSlot 渲染 outerHTML 宿主（无任何测试注入监听或标记）。
		tpl, err := set.Parse("r5_outer_host", `{{import "admin/partials/widget_shell.html"}}<!doctype html><html><head><meta charset="utf-8"><script src="/static/js/ui/htmx.min.js"></script><script src="/static/js/ui/wp-htmx.js"></script></head><body><form id="rf" data-widget-filter><input id="q" name="q" value="v1"><button id="go" type="submit">Apply</button></form>{{yield widgetSlot(id="outer-a", src="/frag", trigger="load", swap="outerHTML", includeSel="#rf", lines=2)}}</body></html>`)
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
	mux.HandleFunc("/frag", func(w http.ResponseWriter, r *http.Request) {
		n := reqs.Add(1)
		if failNext.Swap(false) {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		q := r.URL.Query().Get("q")
		// 服务端返回带 data-widget 与相同 id 的新根，测试 outerHTML 后状态/属性延续。
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<div class="ui-widget" id="outer-a" data-widget><span class="val">%s#%d</span><div class="ui-widget-error" data-widget-error hidden><div data-write-status role="status" hidden></div><button type="button" class="btn btn-sm" data-widget-retry>重试</button></div></div>`, q, n)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('#outer-a .val')?.textContent === 'v1#1'`, 5*time.Second); err != nil {
		body, _ := browser.Eval[string](s, `document.body.innerHTML`)
		t.Fatalf("outerHTML 首载失败: %v; reqs=%d; issues=%+v; body=%s", err, reqs.Load(), s.Issues(), body)
	}
	loaded, _ := browser.Eval[string](s, `document.getElementById('outer-a').getAttribute('data-widget-loaded')`)
	if loaded != "1" {
		t.Fatalf("outerHTML 交换后应延续 data-widget-loaded=1，实际 %q", loaded)
	}

	// 提交共享筛选表单：outerHTML 替换后的节点必须仍被刷新到 v2#2。
	if _, err := browser.Eval[bool](s, `document.getElementById('q').value='v2'; true`); err != nil {
		t.Fatal(err)
	}
	if err := s.Click(`#go`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('#outer-a .val')?.textContent === 'v2#2'`, 5*time.Second); err != nil {
		val, _ := browser.Eval[string](s, `document.getElementById('outer-a')?.outerHTML`)
		t.Fatalf("outerHTML 交换后筛选联动失败: %v; html=%s", err, val)
	}

	// 失败 + 单次重试恢复。
	failNext.Store(true)
	if _, err := browser.Eval[bool](s, `document.getElementById('q').value='v3'; true`); err != nil {
		t.Fatal(err)
	}
	if err := s.Click(`#go`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('outer-a')?.getAttribute('data-widget-state') === 'error'`, 5*time.Second); err != nil {
		t.Fatalf("outerHTML 失败未进入 error 态: %v", err)
	}
	if err := s.Click(`#outer-a [data-widget-retry]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('#outer-a .val')?.textContent === 'v3#4'`, 5*time.Second); err != nil {
		t.Fatalf("outerHTML 重试未恢复到 v3#4: %v", err)
	}
	if got := reqs.Load(); got != 4 {
		t.Fatalf("总请求数=%d，期望 4", got)
	}
	assertNoRuntimeIssues(t, s)
}

func TestRound5TabLazyWidgetAndChartBrowser(t *testing.T) {
	var rfmReqs atomic.Int32
	var failFirst atomic.Bool
	failFirst.Store(true)
	set := round5WidgetSet(t)

	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("/overview", func(w http.ResponseWriter, r *http.Request) {
		tpl, err := set.Parse("r5_tab_host", `{{import "admin/partials/tabs_shell.html"}}{{import "admin/partials/widget_shell.html"}}<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/static/css/ui.min.css"><script src="/static/js/ui/htmx.min.js"></script><script src="/static/js/ui/admin-ui.bundle.min.js"></script></head><body><main class="admin-content">{{yield tabsOpen()}}{{yield tabListOpen()}}{{yield tabButton(panel="p-main", label="概览", active=true)}}{{yield tabButton(panel="p-rfm", label="RFM 分层")}}{{yield tabListClose()}}{{yield tabPanelOpen(panel="p-main", active=true)}}<p id="main-ok">MAIN</p>{{yield tabPanelClose()}}{{yield tabPanelOpen(panel="p-rfm")}}{{yield widgetSlot(id="rfm-w", src="/admin/customers/overview/rfm?from=2026-12-01&to=2026-12-10", trigger="tab", swap="innerHTML", lines=3)}}{{yield tabPanelClose()}}{{yield tabsClose()}}</main></body></html>`)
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
	mux.HandleFunc("/admin/customers/overview/rfm", func(w http.ResponseWriter, r *http.Request) {
		rfmReqs.Add(1)
		if failFirst.Swap(false) {
			http.Error(w, "temporary failure", http.StatusInternalServerError)
			return
		}
		data := &userdto.CustomerCohortPageResp{
			RfmReady: true, ShowSeeAll: true, SelectedProject: "p1",
			Range:   userdto.CustomerOverviewRangeResp{From: "2026-12-01", To: "2026-12-10"},
			RfmVipW: 50.0, RfmPotW: 30.0, RfmLowW: 20.0,
			RfmPotX: 50.0, RfmLowX: 80.0,
			RfmRows: []*userdto.CustomerRfmSegRow{
				{Key: "vip", Label: "高价值", Count: 5, SharePct: 50},
				{Key: "potential", Label: "潜力", Count: 3, SharePct: 30},
				{Key: "low_value", Label: "一般", Count: 2, SharePct: 20},
			},
			RfmScoreSeries: []*userdto.RfmScoreRowResp{
				{Score: 1, Recency: 1, Frequency: 2, Monetary: 1},
				{Score: 5, Recency: 4, Frequency: 3, Monetary: 5},
			},
		}
		out, err := render(t, set, "admin/user/components/customer_rfm_panel.html", data, groupDRenderScope())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(out))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/overview"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('main-ok')?.textContent === 'MAIN'`, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(250 * time.Millisecond)

	// 未激活页签前：0 请求！
	if got := rfmReqs.Load(); got != 0 {
		t.Fatalf("未激活 RFM 页签前不应发请求，实际 %d", got)
	}

	// 首次激活：发 1 次请求并进入 error 态（不破坏主面板）。
	if err := s.Click(`#p-rfm-tab`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('rfm-w')?.getAttribute('data-widget-state') === 'error'`, 5*time.Second); err != nil {
		t.Fatalf("RFM 首次失败未进入 error 态: %v", err)
	}
	if got := rfmReqs.Load(); got != 1 {
		t.Fatalf("首次激活请求数=%d，期望 1", got)
	}

	// 点重试：恢复成功，stacked-svg 与 compare-chart 正常初始化。
	if err := s.Click(`#rfm-w [data-widget-retry]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.querySelector('#rfm-w svg.stacked-svg') && !!document.querySelector('#rfm-w [data-compare-chart] svg.compare-chart-svg polyline')`, 5*time.Second); err != nil {
		html, _ := browser.Eval[string](s, `document.getElementById('rfm-w')?.innerHTML`)
		t.Fatalf("RFM 重试后图表未初始化: %v; html=%s", err, html)
	}
	if got := rfmReqs.Load(); got != 2 {
		t.Fatalf("重试后总请求数=%d，期望 2", got)
	}

	// 来回切换页签不得重复发请求。
	if err := s.Click(`#p-main-tab`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(100 * time.Millisecond)
	if err := s.Click(`#p-rfm-tab`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(200 * time.Millisecond)
	if got := rfmReqs.Load(); got != 2 {
		t.Fatalf("反复切换已加载页签不应重拉，实际 %d", got)
	}

	// 三档视口检查水平溢出。
	for _, vp := range [][2]int64{{1440, 900}, {768, 1024}, {375, 812}} {
		if err := s.Do(chromedp.EmulateViewport(vp[0], vp[1])); err != nil {
			t.Fatal(err)
		}
		_ = s.Sleep(100 * time.Millisecond)
		overflow, err := browser.Eval[bool](s, `document.documentElement.scrollWidth > window.innerWidth + 2`)
		if err != nil {
			t.Fatalf("视口 %dx%d 检查失败: %v", vp[0], vp[1], err)
		}
		if overflow {
			t.Errorf("视口 %dx%d 存在水平溢出", vp[0], vp[1])
		}
	}
	assertNoRuntimeIssues(t, s)
}

func TestRound5SameProjectMultiInstanceIDsBrowser(t *testing.T) {
	set := round5WidgetSet(t)
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("/multi", func(w http.ResponseWriter, r *http.Request) {
		renderOne := func(inst string) string {
			out, err := render(t, set, "admin/system/components/traffic_bindings.html", map[string]any{
				"ProjectID":   "same-proj",
				"InstanceID":  inst,
				"GSCProperty": "sc-domain:example.com",
				"GA4Property": "123456",
				"GSCOptions":  nil,
				"GA4Options":  nil,
				"canAccess":   func(raw string, method ...string) bool { return true },
			}, groupDRenderScope())
			if err != nil {
				t.Fatalf("渲染 traffic_bindings(%s) 失败: %v", inst, err)
			}
			return out
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"></head><body>%s%s</body></html>`, renderOne("a"), renderOne("b"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/multi"); err != nil {
		t.Fatal(err)
	}
	dupIDs, err := browser.Eval[[]string](s, `(function(){
		const seen = new Set(), dups = [];
		for (const el of document.querySelectorAll('[id]')) {
			if (seen.has(el.id)) dups.push(el.id);
			seen.add(el.id);
		}
		return dups;
	})()`)
	if err != nil {
		t.Fatal(err)
	}
	if len(dupIDs) != 0 {
		t.Fatalf("同工程多实例存在重复 DOM ID: %v", dupIDs)
	}
	missingFor, err := browser.Eval[int](s, `(function(){
		let miss = 0;
		for (const lb of document.querySelectorAll('label[for]')) {
			if (!document.getElementById(lb.getAttribute('for'))) miss++;
		}
		return miss;
	})()`)
	if err != nil {
		t.Fatal(err)
	}
	if missingFor != 0 {
		t.Fatalf("存在 %d 个悬空 label[for]", missingFor)
	}
	assertNoRuntimeIssues(t, s)
}
