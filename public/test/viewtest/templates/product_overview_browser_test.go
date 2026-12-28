//go:build uitest

package templates

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/view"
)

// 使用真实整页、片段和后台资产，排行行名记录服务器实际收到的条件。
func TestProductOverviewFiltersBrowser(t *testing.T) {
	const path = "/admin/products/overview"
	var pages, splits atomic.Int32
	var reject, hold atomic.Bool
	started, canceled := make(chan struct{}), make(chan struct{})
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	set := groupDSet(t)
	for endpoint, name := range map[string]string{path: "admin/product/product_overview.html", path + "/split": "admin/product/components/product_overview_split.html"} {
		tmpl, err := set.GetTemplate(name)
		if err != nil {
			t.Fatal(err)
		}
		mux.HandleFunc("GET "+endpoint, func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if endpoint == path {
				pages.Add(1)
			} else {
				splits.Add(1)
				if reject.Swap(false) {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.WriteHeader(http.StatusServiceUnavailable)
					if _, err := w.Write([]byte(`<p data-ui-error role="alert">统计暂不可用</p>`)); err != nil {
						t.Error(err)
					}
					return
				}
				if hold.Swap(false) {
					close(started)
					select {
					case <-r.Context().Done():
						close(canceled)
					case <-time.After(5 * time.Second):
						t.Error("新筛选没有取消旧请求")
					}
					return
				}
			}
			dim := q.Get("dim")
			if dim == "" {
				dim = "attr"
			}
			row := &orderdto.OverviewRankRow{Rank: 1, Label: dim + "-" + q.Get("new") + "-商品", Sub: "p1", Value: 5, ValueText: "5", SharePct: 25}
			data := groupDData(view.ViewMap(&orderdto.ProductOverviewPageResp{
				SelectedProject: q.Get("project"), From: q.Get("from"), To: q.Get("to"), NewDays: 7, Dim: dim, NewOnly: q.Get("new") == "1", TopProducts: []*orderdto.OverviewRankRow{row},
			}))
			vars := groupDRenderScope().VarMap()
			vars.Set("canAccess", data["canAccess"])
			vars.Set("resource", data["resource"])
			var out bytes.Buffer
			if err := tmpl.Execute(&out, vars, data); err != nil {
				t.Errorf("%s 渲染失败: %v", name, err)
				http.Error(w, "模板错误", 500)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if _, err := out.WriteTo(w); err != nil {
				t.Error(err)
			}
		})
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	s := openRound2Browser(t, server.URL)
	start := server.URL + path + "?project=pr1&from=2026-01-01&to=2026-01-08"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	wait := func(expr string) { t.Helper(); must(s.WaitFor("Boolean("+expr+")", 5*time.Second)) }
	click := func(sel string) { t.Helper(); must(s.Click(sel, 4*time.Second)) }
	must(s.Navigate(start))
	wait(`!!document.querySelector("#po-filter .wbd-trigger")`)
	assertSplit := func(n int32, dim, newOnly string) {
		t.Helper()
		wait(fmt.Sprintf(`(() => {
    const q=new URLSearchParams(location.search);
    return q.get('project')==='pr1' && q.get('from')==='2026-01-01' && q.get('to')==='2026-01-08' &&
      q.get('dim')===%q && (q.get('new')||'')===%q &&
      document.querySelector('#po-split')?.textContent.includes(%q)
  })()`, dim, newOnly, dim+"-"+newOnly+"-商品"))
		if pages.Load() != 1 || splits.Load() != n {
			t.Fatalf("整页请求 %d 次、局部请求 %d 次，预期 1 和 %d", pages.Load(), splits.Load(), n)
		}
	}
	click(`#po-filter input[name="dim"][value="brand"] + span`)
	assertSplit(1, "brand", "")
	click(`#po-filter input[name="new"][value="1"] + span`)
	assertSplit(2, "brand", "1")
	click(`#po-filter input[name="dim"][value="tag"] + span`)
	assertSplit(3, "tag", "1")
	click(`.filter-chip-remove[aria-label*="新品"]`)
	assertSplit(4, "tag", "")
	click(`#po-filter input[name="new"][value="1"] + span`)
	assertSplit(5, "tag", "1")

	// 失败时不能把未生效筛选写入地址，重试后只提交一次。
	reject.Store(true)
	click(`#po-filter input[name="dim"][value="category"] + span`)
	wait(`!!document.querySelector('#po-split [data-read-retry]')`)
	assertSplit(6, "tag", "1")
	click(`#po-split [data-read-retry]`)
	assertSplit(7, "category", "1")

	// 快速切换时先前的请求必须取消。
	hold.Store(true)
	click(`#po-filter input[name="dim"][value="brand"] + span`)
	select {
	case <-started:
	case <-time.After(4 * time.Second):
		t.Fatal("没有收到品牌请求")
	}
	click(`#po-filter input[name="dim"][value="tag"] + span`)
	select {
	case <-canceled:
	case <-time.After(4 * time.Second):
		t.Fatal("切换到标签后品牌请求仍未取消")
	}
	assertSplit(9, "tag", "1")

	click("#po-filter .wbd-trigger")
	click(`.wbd-pop [data-preset="today"]`)
	wait(`(() => {const q=new URLSearchParams(location.search);return q.get('from')&&q.get('from')===q.get('to')&&q.get('new')==='1'&&q.get('dim')==='tag'&&document.querySelector('#po-split')?.textContent.includes('tag-1-商品')})()`)
	if pages.Load() != 2 || splits.Load() != 9 {
		t.Fatalf("日期筛选应只触发一次整页请求，收到 %d/%d", pages.Load(), splits.Load())
	}
	click(".filter-summary-clear")
	wait(`location.search==='?project=pr1' && document.querySelector('#po-split')?.textContent.includes('attr--商品')`)
	must(s.Do(chromedp.EmulateViewport(375, 812)))
	must(s.Navigate(start))
	wait(`document.querySelector("#po-filter .wbd-trigger") && document.documentElement.scrollWidth<=innerWidth+1`)
	assertNoRuntimeIssues(t, s)

	// 禁止脚本时仍可通过原生单选和查询按钮提交相同的 GET 条件。
	must(s.Do(chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		_, err := cdp.Call(ctx, target, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
		return err
	}), chromedp.Navigate(start)))
	click(`#po-filter input[name="dim"][value="category"] + span`)
	click(`#po-filter button[type="submit"]`)
	wait(`new URLSearchParams(location.search).get('dim')==='category' && document.querySelector('#po-split')?.textContent.includes('category--商品')`)
}
