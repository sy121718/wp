//go:build uitest

package templates

import (
	"context"
	"fmt"
	"github.com/chromedp/chromedp"
	seodto "go_wp/internal/module/seo/dto"
	"go_wp/pkg/test/browser"
	jet "go_wp/pkg/view/engine"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func mountStaticAssets(mux *http.ServeMux) {
	uiFS := http.FileServer(http.Dir(filepath.Join("..", "..", "pkg", "view", "ui", "assets")))
	tplFS := http.FileServer(http.Dir("static"))
	mux.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/static/")
		if _, err := os.Stat(filepath.Join("static", rel)); err == nil {
			http.StripPrefix("/static/", tplFS).ServeHTTP(w, r)
			return
		}
		http.StripPrefix("/static/", uiFS).ServeHTTP(w, r)
	})
}

func openRound2Browser(t *testing.T, base string) *browser.Session {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	t.Cleanup(cancel)
	s, err := browser.Open(ctx, browser.Options{Base: base, Headless: true})
	if err != nil {
		t.Fatalf("启动浏览器失败: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func assertNoRuntimeIssues(t *testing.T, s *browser.Session) {
	t.Helper()
	for _, iss := range s.Issues() {
		if iss.Kind == "异常" {
			t.Errorf("浏览器运行时错误 [%s]: %s", iss.Kind, iss.Detail)
		}
	}
}

func TestRound2MediaLibraryCategoryPermissionsBrowser(t *testing.T) {
	cases := []struct {
		name      string
		buttons   map[string]bool
		wantAdd   int
		wantEdit  int
		wantDel   int
		wantModal bool
		wantBulk  bool
		wantAddBt bool
	}{
		{"无分类与批量权", map[string]bool{}, 0, 0, 0, false, false, false},
		{"仅分类新增", map[string]bool{"media.category_create": true}, 2, 0, 0, true, false, true},
		{"仅分类编辑", map[string]bool{"media.category_update": true}, 0, 2, 0, true, false, false},
		{"仅分类删除", map[string]bool{"media.category_delete": true}, 0, 0, 2, false, false, false},
		{"仅批量下载", map[string]bool{"media.download_batch": true}, 0, 0, 0, false, true, false},
		{"仅删除附件", map[string]bool{"media.delete": true}, 0, 0, 0, false, true, false},
		{
			"全部分类与批量权限",
			map[string]bool{
				"media.category_create": true,
				"media.category_update": true,
				"media.category_delete": true,
				"media.download_batch":  true,
				"media.delete":          true,
			},
			2, 2, 2, true, true, true,
		},
	}

	var curButtons map[string]bool
	var mu sync.Mutex
	set := groupDSet(t)

	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("/admin/media", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		btns := curButtons
		mu.Unlock()
		mediaPaths := map[string]string{
			"media.category_create": "/api/media/category/create",
			"media.category_update": "/api/media/category/update",
			"media.category_delete": "/api/media/category/delete",
			"media.download_batch":  "/api/media/download/batch",
			"media.delete":          "/api/media/delete",
		}
		data := map[string]any{
			"canAccess": func(path string, method ...string) bool {
				for code, p := range mediaPaths {
					if btns[code] && p == path {
						return true
					}
				}
				return false
			},
			"jsVer": "1",
		}
		out, err := render(t, set, "admin/media/media.html", data, groupDRenderScope())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(out))
	})
	mux.HandleFunc("/api/media/category/tree", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"ok","data":[{"id":1,"parent_id":0,"category_name":"产品图","children":[{"id":2,"parent_id":1,"category_name":"主图","children":[]}]}]}`))
	})
	mux.HandleFunc("/api/media/list", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"ok","data":{"list":[{"id":"9007199254740993","file_name":"hero.png","file_type":"image","url":"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='64' height='64'/%3E","mime_type":"image/svg+xml","file_size":2048,"storage_type":"local","create_time":"2026-12-01"}],"total":1,"page":1,"limit":24,"pagination":{"Page":1,"Pages":1,"Total":1,"Limit":24,"HasPagination":false,"HasPrev":false,"HasNext":false}}}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mu.Lock()
			curButtons = tc.buttons
			mu.Unlock()
			s := openRound2Browser(t, srv.URL)
			if err := s.Navigate(srv.URL + "/admin/media"); err != nil {
				t.Fatalf("打开媒体库失败: %v", err)
			}
			if err := s.WaitFor(`document.querySelectorAll('#ml-tree .media-tree-label').length >= 2 && !!document.querySelector('#ml-grid .media-card')`, 5*time.Second); err != nil {
				t.Fatalf("等待媒体分类树或附件列表失败，浏览器问题=%+v，错误=%v", s.Issues(), err)
			}
			type domState struct {
				AddCnt   int  `json:"add"`
				EditCnt  int  `json:"edit"`
				DelCnt   int  `json:"del"`
				HasModal bool `json:"modal"`
				HasBulk  bool `json:"bulk"`
				HasAddBt bool `json:"addBt"`
			}
			res, err := browser.Eval[domState](s, `(function(){
				var btns = Array.from(document.querySelectorAll('.media-tree-actions button'));
				return {
					add: btns.filter(function(b){ return b.textContent.trim() === '＋'; }).length,
					edit: btns.filter(function(b){ return b.textContent.trim() === '✎'; }).length,
					del: btns.filter(function(b){ return b.textContent.trim() === '✕'; }).length,
					modal: !!document.getElementById('ml-cat-modal'),
					bulk: !!document.getElementById('ml-bulk-bar'),
					addBt: !!document.getElementById('ml-category-add')
				};
			})()`)
			if err != nil {
				t.Fatalf("检查分类树 DOM 失败: %v", err)
			}
			if res.AddCnt != tc.wantAdd || res.EditCnt != tc.wantEdit || res.DelCnt != tc.wantDel {
				t.Errorf("分类树操作按钮数量不符: got (add=%d, edit=%d, del=%d), want (%d, %d, %d)",
					res.AddCnt, res.EditCnt, res.DelCnt, tc.wantAdd, tc.wantEdit, tc.wantDel)
			}
			if res.HasModal != tc.wantModal {
				t.Errorf("ml-cat-modal 存在性 = %v, want %v", res.HasModal, tc.wantModal)
			}
			if res.HasBulk != tc.wantBulk {
				t.Errorf("ml-bulk-bar 存在性 = %v, want %v", res.HasBulk, tc.wantBulk)
			}
			if res.HasAddBt != tc.wantAddBt {
				t.Errorf("ml-category-add 存在性 = %v, want %v", res.HasAddBt, tc.wantAddBt)
			}
			// 切换列表视图再切回网格视图，验证无 JS 错误。
			if err := s.Click(`#ml-view-list`, 3*time.Second); err != nil {
				t.Fatalf("切换列表视图失败: %v", err)
			}
			if err := s.WaitFor(`!!document.querySelector('#ml-table:not([hidden]) #ml-table-body tr') && document.getElementById('ml-grid').hidden`, 3*time.Second); err != nil {
				t.Fatalf("列表未显示附件: %v", err)
			}
			if err := s.Click(`#ml-view-grid`, 3*time.Second); err != nil {
				t.Fatalf("切回网格视图失败: %v", err)
			}
			if err := s.WaitFor(`!!document.querySelector('#ml-grid:not([hidden]) .media-card') && document.getElementById('ml-table').hidden`, 3*time.Second); err != nil {
				t.Fatalf("网格未显示附件: %v", err)
			}
			assertNoRuntimeIssues(t, s)
		})
	}
}

func TestRound2IndexingLazyLoadAndViewportsBrowser(t *testing.T) {
	var sitemapReqs, crawlReqs atomic.Int32
	indexingSet := groupDSet(t)

	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("/admin/traffic/indexing", func(w http.ResponseWriter, r *http.Request) {
		data := defectPageData(&seodto.IndexingPageResp{
			Projects: []seodto.ProjectOption{{ID: "p1", Name: "主站"}},
			Selected: "p1",
		})
		data["canAccess"] = func(raw string, method ...string) bool { return true }
		out, err := render(t, indexingSet, "admin/traffic/indexing.html", data, groupDRenderScope())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(out))
	})
	mux.HandleFunc("/admin/traffic/index/sitemap", func(w http.ResponseWriter, r *http.Request) {
		sitemapReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<div id="sitemap-loaded">Sitemap OK</div>`))
	})
	mux.HandleFunc("/admin/traffic/index/crawl", func(w http.ResponseWriter, r *http.Request) {
		crawlReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<div id="crawl-panel" class="card card-body">Crawl OK</div>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/admin/traffic/indexing"); err != nil {
		t.Fatalf("加载索引页失败: %v", err)
	}
	if err := s.WaitFor(`!!document.getElementById('sitemap-loaded')`, 5*time.Second); err != nil {
		t.Fatalf("等待 sitemap 首载超时: %v", err)
	}
	_ = s.Sleep(300 * time.Millisecond)

	if got := sitemapReqs.Load(); got != 1 {
		t.Errorf("默认页签 sitemap 首载请求数 = %d，期望 1", got)
	}
	if got := crawlReqs.Load(); got != 0 {
		t.Fatalf("非默认隐藏页签 crawl 未激活前不应发请求，实际 %d", got)
	}

	// 首次激活抓取记录页签：触发唯一一次首载。
	if err := s.Click(`[aria-controls="ix-crawl"]`, 3*time.Second); err != nil {
		t.Fatalf("点击抓取记录页签失败: %v", err)
	}
	if err := s.WaitFor(`document.getElementById('crawl-panel')?.textContent?.includes('Crawl OK')`, 5*time.Second); err != nil {
		t.Fatalf("等待 crawl 首载超时: %v", err)
	}
	_ = s.Sleep(200 * time.Millisecond)
	if got := crawlReqs.Load(); got != 1 {
		t.Errorf("首次激活抓取页签后请求数 = %d，期望 1", got)
	}

	// 反复切换页签不得重复初始化首载。
	if err := s.Click(`[aria-controls="ix-overview"]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(100 * time.Millisecond)
	if err := s.Click(`[aria-controls="ix-crawl"]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(250 * time.Millisecond)
	if got := crawlReqs.Load(); got != 1 {
		t.Errorf("重复切换页签不应重拉 crawl，实际 %d", got)
	}

	// 三档视口 (1440 / 768 / 375) 溢出检查。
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

const readScripts = `
<script defer src="/static/js/ui/_util.js"></script>
<script defer src="/static/js/ui/primitives.js"></script>
<script defer src="/static/js/ui/request.js"></script>
<script defer src="/static/js/ui/tabs.js"></script>
<script defer src="/static/js/ui/read.js"></script>
<script defer src="/static/js/ui/index.js"></script>`

func TestRound2MultiInstanceFilterLinkageAndLateResponseBrowser(t *testing.T) {
	var aReqs, bReqs, cReqs atomic.Int32
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("/host", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8">
` + readScripts + `
</head><body>
<form id="shared-filter" method="get" action="/frag/a" data-read-target="#inst-a" data-read-swap="innerHTML">
  <input id="q-input" name="q" value="init">
  <button id="go-btn" type="submit">Apply</button>
</form>
<div id="inst-a" data-widget data-widget-state="loading" data-read-src="/frag/a?q=init" data-read-trigger="load" data-read-target="this" data-read-swap="innerHTML"></div>
<div id="inst-b" hidden data-widget data-widget-state="loading" data-read-src="/frag/b?q=init" data-read-trigger="intersect" data-read-target="this" data-read-swap="innerHTML"></div>
<div id="inst-c" data-widget data-widget-state="loading" data-read-src="/frag/c?q=init" data-read-trigger="load" data-read-target="this" data-read-swap="innerHTML"></div>
</body></html>`))
	})
	mux.HandleFunc("/frag/a", func(w http.ResponseWriter, r *http.Request) {
		aReqs.Add(1)
		q := r.URL.Query().Get("q")
		if q == "slow" {
			select {
			case <-time.After(350 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<span class="a-val">%s</span>`, q)
	})
	mux.HandleFunc("/frag/b", func(w http.ResponseWriter, r *http.Request) {
		bReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<span class="b-val">b-ok</span>`))
	})
	mux.HandleFunc("/frag/c", func(w http.ResponseWriter, r *http.Request) {
		cReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<span class="c-val">c-init</span>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/host"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.querySelector('.a-val') && !!document.querySelector('.c-val')`, 5*time.Second); err != nil {
		t.Fatalf("等待多实例首载超时: %v", err)
	}
	_ = s.Sleep(150 * time.Millisecond)

	if aReqs.Load() != 1 || bReqs.Load() != 0 || cReqs.Load() != 1 {
		t.Fatalf("首载计数不符: A=%d B=%d C=%d (期望 1/0/1)", aReqs.Load(), bReqs.Load(), cReqs.Load())
	}

	// 快速连续提交 slow -> fast，验证迟到 slow 不会覆盖 fast，且 C 与隐藏 B 不受影响。
	if _, err := browser.Eval[bool](s, `(function(){
		var inp = document.getElementById('q-input');
		var btn = document.getElementById('go-btn');
		inp.value = 'slow';
		btn.click();
		setTimeout(function(){ inp.value = 'fast'; btn.click(); }, 50);
		return true;
	})()`); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(600 * time.Millisecond)
	aText, err := browser.Eval[string](s, `document.getElementById('inst-a').textContent.trim()`)
	if err != nil {
		t.Fatal(err)
	}
	cText, err := browser.Eval[string](s, `document.getElementById('inst-c').textContent.trim()`)
	if err != nil {
		t.Fatal(err)
	}
	if aText != "fast" {
		t.Errorf("迟到 slow 响应污染了实例 A: got %q, want %q", aText, "fast")
	}
	if cText != "c-init" || cReqs.Load() != 1 {
		t.Errorf("无关实例 C 被影响: text=%q reqs=%d", cText, cReqs.Load())
	}
	if bReqs.Load() != 0 {
		t.Errorf("隐藏未加载实例 B 不应被刷新: reqs=%d", bReqs.Load())
	}
	assertNoRuntimeIssues(t, s)
}

func TestRound3Section72FullLinkageBrowser(t *testing.T) {
	var aReqs, bReqs, cReqs atomic.Int32
	var bMu sync.Mutex
	var bFirstQ string
	var aErrOnce atomic.Bool

	// 通过真实 Jet 引擎 + 生产 widget_shell.html 渲染宿主页面，
	// 测试脚本不注入 preventDefault、wb:content-ready 或 data-widget-loaded 等任何联动逻辑。
	widgetSet := groupDSet(t)

	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("/host72", func(w http.ResponseWriter, r *http.Request) {
		data := map[string]any{
			"canAccess": func(string, ...string) bool { return true },
		}
		var sb strings.Builder
		sb.WriteString(`<!doctype html><html><head><meta charset="utf-8">` + readScripts + `</head><body><div data-request-progress data-msg-error="加载失败" data-msg-network="网络异常" data-retry="重试"></div><form id="shared-filter" data-widget-filter><input id="q-input" name="q" value="init"><button id="go-btn" type="submit">Apply</button></form>`)
		renderSlot := func(id, src, includeSel, trigger, swap string) string {
			tpl, err := widgetSet.Parse("host72-"+id, fmt.Sprintf(`{{import "admin/partials/widget_shell.html"}}{{yield widgetSlot(id=%q, src=%q, includeSel=%q, trigger=%q, swap=%q)}}`, id, src, includeSel, trigger, swap))
			if err != nil {
				t.Fatalf("解析 widgetSlot 失败: %v", err)
			}
			vars := make(jet.VarMap)
			vars.Set("t", groupDRenderScope().Translate)
			vars.Set("canAccess", data["canAccess"])
			var out strings.Builder
			if err := tpl.Execute(&out, vars, data); err != nil {
				t.Fatalf("渲染 widgetSlot 失败: %v", err)
			}
			return out.String()
		}
		sb.WriteString(`<section id="panel-a">`)
		sb.WriteString(renderSlot("inst-a", "/frag72/a", "#shared-filter", "load", "innerHTML"))
		sb.WriteString(`<button id="page-a-2" type="button" data-read-src="/frag72/a?page=2" data-read-include="#shared-filter" data-read-target="#inst-a" data-read-swap="innerHTML">A 第2页</button></section>`)
		sb.WriteString(`<section id="panel-b" hidden>`)
		sb.WriteString(renderSlot("inst-b", "/frag72/b", "#shared-filter", "intersect", "innerHTML"))
		sb.WriteString(`</section><section id="panel-c">`)
		sb.WriteString(renderSlot("inst-c", "/frag72/c?p=1", "", "load", "innerHTML"))
		sb.WriteString(`</section></body></html>`)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(sb.String()))
	})
	mux.HandleFunc("/frag72/a", func(w http.ResponseWriter, r *http.Request) {
		aReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		q := r.URL.Query().Get("q")
		pg := r.URL.Query().Get("page")
		if pg == "" {
			pg = "1"
		}
		if q == "slow-ok" || q == "slow-fail" {
			select {
			case <-time.After(300 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		if q == "slow-fail" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`<div data-ui-error role="alert">late fail</div>`))
			return
		}
		if q == "err-once" && aErrOnce.CompareAndSwap(true, false) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`<div data-ui-error role="alert">temp error</div>`))
			return
		}
		_, _ = fmt.Fprintf(w, `<span class="a-val">%s#%s</span>`, q, pg)
	})
	mux.HandleFunc("/frag72/b", func(w http.ResponseWriter, r *http.Request) {
		n := bReqs.Add(1)
		q := r.URL.Query().Get("q")
		bMu.Lock()
		if n == 1 {
			bFirstQ = q
		}
		bMu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<span class="b-val">%s</span>`, q)
	})
	mux.HandleFunc("/frag72/c", func(w http.ResponseWriter, r *http.Request) {
		cReqs.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<span class="c-val">c-p1</span>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/host72"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.querySelector('.a-val') && !!document.querySelector('.c-val')`, 5*time.Second); err != nil {
		htmlA, _ := browser.Eval[string](s, `document.getElementById('inst-a')?.outerHTML || ''`)
		t.Fatalf("等待初始加载超时: aReqs=%d cReqs=%d htmlA=%q issues=%+v err=%v", aReqs.Load(), cReqs.Load(), htmlA, s.Issues(), err)
	}
	_ = s.Sleep(150 * time.Millisecond)
	if aReqs.Load() != 1 || bReqs.Load() != 0 || cReqs.Load() != 1 {
		t.Fatalf("步骤0 首载计数不符: A=%d B=%d C=%d (期望 1/0/1)", aReqs.Load(), bReqs.Load(), cReqs.Load())
	}

	submitFilter := func(val string) {
		t.Helper()
		if _, err := browser.Eval[bool](s, fmt.Sprintf(`(function(){
			document.getElementById('q-input').value = %q;
			document.getElementById('go-btn').click();
			return true;
		})()`, val)); err != nil {
			t.Fatal(err)
		}
	}

	// 1. 提交 q=v1：仅 A 刷新一次，B 仍隐藏 0 请求，C 不变。
	submitFilter("v1")
	if err := s.WaitFor(`document.getElementById('inst-a').textContent.trim() === 'v1#1'`, 4*time.Second); err != nil {
		t.Fatalf("步骤1 A 未更新到 v1#1: %v", err)
	}
	_ = s.Sleep(150 * time.Millisecond)
	if aReqs.Load() != 2 || bReqs.Load() != 0 || cReqs.Load() != 1 {
		t.Fatalf("步骤1 计数不符: A=%d B=%d C=%d (期望 2/0/1)", aReqs.Load(), bReqs.Load(), cReqs.Load())
	}

	// 2. 激活 B：B 的首次请求必须携带最新值 v1（不是 init），且重复显隐不重复首载。
	if _, err := browser.Eval[bool](s, `document.getElementById('panel-b').hidden = false; true`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('inst-b').textContent.trim() === 'v1'`, 4*time.Second); err != nil {
		t.Fatalf("步骤2 B 未拿到最新条件 v1: %v", err)
	}
	_ = s.Sleep(150 * time.Millisecond)
	bMu.Lock()
	gotBFirst := bFirstQ
	bMu.Unlock()
	if gotBFirst != "v1" || bReqs.Load() != 1 {
		t.Fatalf("步骤2 B 首次请求参数=%q reqs=%d (期望 v1 / 1)", gotBFirst, bReqs.Load())
	}
	if _, err := browser.Eval[bool](s, `document.getElementById('panel-b').hidden = true; document.getElementById('panel-b').hidden = false; true`); err != nil {
		t.Fatal(err)
	}
	_ = s.Sleep(150 * time.Millisecond)
	if bReqs.Load() != 1 {
		t.Fatalf("步骤2 重复显隐不应重拉 B: reqs=%d", bReqs.Load())
	}

	// 3. 提交 q=v2：已加载的 A 和 B 各刷新一次，C 不动。
	submitFilter("v2")
	if err := s.WaitFor(`document.getElementById('inst-a').textContent.trim() === 'v2#1' && document.getElementById('inst-b').textContent.trim() === 'v2'`, 4*time.Second); err != nil {
		aT, _ := browser.Eval[string](s, `document.getElementById('inst-a').textContent.trim()`)
		bT, _ := browser.Eval[string](s, `document.getElementById('inst-b').textContent.trim()`)
		bLoaded, _ := browser.Eval[string](s, `document.getElementById('inst-b').getAttribute('data-widget-loaded') || ''`)
		t.Fatalf("步骤3 A/B 未共同刷新到 v2: A=%q(%d) B=%q(%d,loaded=%q) C=%d err=%v", aT, aReqs.Load(), bT, bReqs.Load(), bLoaded, cReqs.Load(), err)
	}
	_ = s.Sleep(150 * time.Millisecond)
	if aReqs.Load() != 3 || bReqs.Load() != 2 || cReqs.Load() != 1 {
		t.Fatalf("步骤3 计数不符: A=%d B=%d C=%d (期望 3/2/1)", aReqs.Load(), bReqs.Load(), cReqs.Load())
	}

	// 4. A 翻页不改变 B、C。
	if err := s.Click(`#page-a-2`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('inst-a').textContent.trim() === 'v2#2'`, 4*time.Second); err != nil {
		t.Fatalf("步骤4 A 翻页失败: %v", err)
	}
	if bReqs.Load() != 2 || cReqs.Load() != 1 {
		t.Fatalf("步骤4 A 翻页污染了 B/C: B=%d C=%d", bReqs.Load(), cReqs.Load())
	}

	// 5. 快速连续提交：迟到成功（slow-ok -> fast-1）与迟到失败（slow-fail -> fast-2）均不得污染新结果。
	submitFilter("slow-ok")
	_ = s.Sleep(50 * time.Millisecond)
	submitFilter("fast-1")
	_ = s.Sleep(450 * time.Millisecond)
	aText, _ := browser.Eval[string](s, `document.getElementById('inst-a').textContent.trim()`)
	if aText != "fast-1#1" {
		t.Fatalf("步骤5 迟到成功污染了 A: got %q, want fast-1#1", aText)
	}
	submitFilter("slow-fail")
	_ = s.Sleep(50 * time.Millisecond)
	submitFilter("fast-2")
	_ = s.Sleep(450 * time.Millisecond)
	aText, _ = browser.Eval[string](s, `document.getElementById('inst-a').textContent.trim()`)
	hasErrAfterLateFail, _ := browser.Eval[bool](s, `!!document.querySelector('#inst-a [data-read-error]')`)
	if aText != "fast-2#1" || hasErrAfterLateFail {
		t.Fatalf("步骤5 迟到失败污染了 A: text=%q hasErr=%v", aText, hasErrAfterLateFail)
	}

	// 6. A 可恢复读取失败：仅 A 显示可重试错误区，单次重试只发 1 请求并恢复。
	aErrOnce.Store(true)
	submitFilter("err-once")
	if err := s.WaitFor(`!!document.querySelector('#inst-a [data-read-retry]')`, 4*time.Second); err != nil {
		inner, _ := browser.Eval[string](s, `document.getElementById('inst-a').innerHTML`)
		t.Fatalf("步骤6 A 失败后未显示重试按钮: inner=%q issues=%+v err=%v", inner, s.Issues(), err)
	}
	bText, _ := browser.Eval[string](s, `document.getElementById('inst-b').textContent.trim()`)
	if bText != "err-once" {
		t.Fatalf("步骤6 B 应正常加载 err-once，实际 %q", bText)
	}
	beforeRetry := aReqs.Load()
	if err := s.Click(`#inst-a [data-read-retry]`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('inst-a').textContent.trim() === 'err-once#1'`, 4*time.Second); err != nil {
		t.Fatalf("步骤6 A 重试未恢复: %v", err)
	}
	if delta := aReqs.Load() - beforeRetry; delta != 1 {
		t.Fatalf("步骤6 单次重试请求数=%d，期望 1", delta)
	}

	// 7. 移除 A 后再次筛选：A 不再发请求，B 正常更新。
	beforeRmA := aReqs.Load()
	if _, err := browser.Eval[bool](s, `document.getElementById('inst-a').remove(); true`); err != nil {
		t.Fatal(err)
	}
	submitFilter("after-rm")
	if err := s.WaitFor(`document.getElementById('inst-b').textContent.trim() === 'after-rm'`, 4*time.Second); err != nil {
		t.Fatalf("步骤7 B 未更新到 after-rm: %v", err)
	}
	_ = s.Sleep(150 * time.Millisecond)
	if aReqs.Load() != beforeRmA {
		t.Fatalf("步骤7 已移除的 A 仍发出 %d 次请求", aReqs.Load()-beforeRmA)
	}
	assertNoRuntimeIssues(t, s)
}
