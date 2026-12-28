//go:build uitest

package templates

import (
	"github.com/chromedp/chromedp"
	"go_wp/pkg/test/browser"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func batch1TaskDetailData() map[string]any {
	return map[string]any{
		"lang":       "zh-CN",
		"title":      "任务详情",
		"menu":       "ai",
		"csrf_token": "tok",
		"canAccess":  func(string, ...string) bool { return true },
		"Job": map[string]any{
			"ID": "j1", "ProjectID": "p1", "Goal": "汇总退款条款", "State": "running",
			"Succeeded": 1, "Total": 3, "CostAmount": "0.12", "Currency": "USD",
			"WaitingReason": "", "CanStart": false, "CanPause": true, "CanResume": false, "CanCancel": true,
		},
		"Nodes": []map[string]any{
			{"Key": "n1", "Role": "planner", "Title": "规划", "State": "pending", "Attempts": 0, "Result": "", "Evidence": "", "Error": "", "StartedAt": "2026-01-01 10:00", "FinishedAt": ""},
			{"Key": "n2", "Role": "writer", "Title": "起草", "State": "running", "Attempts": 1, "Result": "", "Evidence": "", "Error": "", "StartedAt": "2026-01-01 10:01", "FinishedAt": ""},
			{"Key": "n3", "Role": "checker", "Title": "核验", "State": "succeeded", "Attempts": 1, "Result": "ok", "Evidence": "e1", "Error": "", "StartedAt": "2026-01-01 10:02", "FinishedAt": "2026-01-01 10:03"},
			{"Key": "n4", "Role": "fixer", "Title": "修复", "State": "failed", "Attempts": 2, "Result": "", "Evidence": "", "Error": "timeout", "StartedAt": "2026-01-01 10:04", "FinishedAt": "2026-01-01 10:05"},
			{"Key": "n5", "Role": "cleanup", "Title": "收尾", "State": "cancelled", "Attempts": 0, "Result": "", "Evidence": "", "Error": "", "StartedAt": "2026-01-01 10:06", "FinishedAt": ""},
		},
		"ToolCalls": []map[string]any{
			{"Operation": "search", "Target": "doc-1", "Status": "started", "Attempt": 1, "Readback": "", "Error": "", "CreatedAt": "2026-01-01 10:01"},
			{"Operation": "fetch", "Target": "doc-2", "Status": "succeeded", "Attempt": 1, "Readback": "ok", "Error": "", "CreatedAt": "2026-01-01 10:02"},
			{"Operation": "write", "Target": "doc-3", "Status": "failed", "Attempt": 2, "Readback": "", "Error": "err", "CreatedAt": "2026-01-01 10:03"},
			{"Operation": "sync", "Target": "doc-4", "Status": "unknown", "Attempt": 1, "Readback": "", "Error": "", "CreatedAt": "2026-01-01 10:04"},
			{"Operation": "custom", "Target": "doc-5", "Status": "deferred", "Attempt": 1, "Readback": "", "Error": "", "CreatedAt": "2026-01-01 10:05"},
		},
		"Events": []map[string]any{
			{"Seq": 1, "Kind": "job.started", "Payload": "{}", "CreatedAt": "2026-01-01 10:00"},
		},
		"Approvals": []map[string]any{
			{"Operation": "publish", "Target": "p-1", "Status": "pending", "ExpiresAt": "2026-01-02 10:00", "Note": "待确认"},
			{"Operation": "update", "Target": "p-2", "Status": "approved", "ExpiresAt": "2026-01-02 10:00", "Note": ""},
			{"Operation": "delete", "Target": "p-3", "Status": "rejected", "ExpiresAt": "2026-01-02 10:00", "Note": "驳回"},
			{"Operation": "other", "Target": "p-4", "Status": "expired", "ExpiresAt": "2026-01-02 10:00", "Note": ""},
		},
		"Verdicts": []map[string]any{
			{"Decision": "pass", "Writer": "w1", "Reviewer": "r1", "Note": "ok", "CreatedAt": "2026-01-01 10:05"},
			{"Decision": "revise", "Writer": "w1", "Reviewer": "r2", "Note": "fix", "CreatedAt": "2026-01-01 10:06"},
			{"Decision": "reject", "Writer": "w1", "Reviewer": "r3", "Note": "no", "CreatedAt": "2026-01-01 10:07"},
		},
	}
}

func TestBatch1AITaskDetailBrowser(t *testing.T) {
	zhPage := renderAdminPage(t, "ai/task_detail.html", batch1TaskDetailData())
	enPage := followupEnglishPage(t, "admin/ai/task_detail.html", batch1TaskDetailData())

	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(zhPage))
	})
	mux.HandleFunc("GET /en", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(enPage))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	text, err := browser.Eval[string](s, `document.body.textContent`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"待领取", "运行中", "已完成", "失败", "已取消",
		"已发起", "成功", "结果未知", "deferred",
		"待审批", "已通过", "已驳回", "expired",
		"通过", "返工", "拒绝",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("任务详情中文页面缺少 x-switch 分支文案 %q", want)
		}
	}
	// 全局 AI 悬浮球在主内容区外保留运行时模板，任务详情中的分支应已在服务端展开。
	detailOK, err := browser.Eval[bool](s, `(() => {
		const detail = document.getElementById('adminMainContent');
		return !!detail && detail.querySelectorAll('table').length === 5 &&
			!detail.querySelector('template, [x-switch], [x-case], [x-default]');
	})()`)
	if err != nil || !detailOK {
		t.Fatalf("任务详情表格缺失或分支未展开: %v %v", detailOK, err)
	}

	if err := s.Do(chromedp.EmulateViewport(390, 844)); err != nil {
		t.Fatal(err)
	}
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	narrowOK, err := browser.Eval[bool](s, `Array.from(document.querySelectorAll('.table-wrap')).every(w => w.getBoundingClientRect().right <= window.innerWidth + 1)`)
	if err != nil || !narrowOK {
		t.Fatalf("窄屏下表格滚动容器超出视口: %v %v", narrowOK, err)
	}

	if err := s.Navigate(srv.URL + "/en"); err != nil {
		t.Fatal(err)
	}
	enText, err := browser.Eval[string](s, `document.body.textContent`)
	if err != nil || !strings.Contains(enText, "EN[aiNodeWait]") || !strings.Contains(enText, "EN[aiToolUnknown]") || !strings.Contains(enText, "EN[aiVerdictRevise]") {
		t.Fatalf("英文页面缺少 x-switch 译文: %v", err)
	}
	assertNoRuntimeIssues(t, s)
}

func batch1ArticleEditData(canSEO, canNewCat bool) map[string]any {
	return map[string]any{
		"lang":            "zh-CN",
		"title":           "编辑文章",
		"menu":            "content",
		"jsVer":           "test",
		"csrf_token":      "tok",
		"IsNew":           false,
		"EditUnavailable": false,
		"Score":           map[string]any{"OK": true, "Total": 86, "Grade": "A"},
		"Form": map[string]any{
			"ID": "art-1", "ProjectID": "p1", "Title": "初始标题", "Slug": "hello",
			"Excerpt": "摘要", "Body": "<p>正文</p>", "BodyMode": "rich", "BodyBlockID": "",
			"Revision": 2, "UpdatedAt": "2026-01-01 10:00",
			"CategoryID": "", "CategoryIDs": []string{}, "FeaturedImage": "", "FeaturedImageAlt": "",
			"SEOTitle": "", "SEODescription": "", "FocusKeyword": "",
		},
		"CategoryOptions": []map[string]any{},
		"Sites":           []map[string]any{},
		"canAccess": func(path string, methods ...string) bool {
			switch path {
			case "/api/content/list", "/admin/articles/seo/drawer":
				return canSEO
			case "/api/content/create", "/admin/article-categories/new":
				return canNewCat
			case "/api/content/update":
				return true
			}
			return false
		},
		"resource": func(path, method string) *pageview.Resource {
			base, _, _ := strings.Cut(path, "?")
			if method == "GET" && (base == "/admin/articles/seo/drawer" && !canSEO || base == "/admin/article-categories/new" && !canNewCat) {
				return nil
			}
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	}
}

func TestBatch1ArticleEditDrawerBrowser(t *testing.T) {
	page := renderAdminPage(t, "content/article_edit.html", batch1ArticleEditData(true, true))
	deniedPage := renderAdminPage(t, "content/article_edit.html", batch1ArticleEditData(false, false))

	var seoLoads, catLoads, posts atomic.Int32
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("GET /denied", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(deniedPage))
	})
	mux.HandleFunc("GET /admin/articles/seo/drawer", func(w http.ResponseWriter, r *http.Request) {
		seoLoads.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<div data-drawer-fragment data-drawer-readonly><p>SEO 评分模拟片段</p><div class="form-actions"><button type="button" class="btn" data-drawer-close>关闭</button></div></div>`))
	})
	mux.HandleFunc("GET /admin/article-categories/new", func(w http.ResponseWriter, r *http.Request) {
		catLoads.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<form data-drawer-fragment method="post" action="/admin/article-categories/create"><p>新建分类模拟抽屉</p><button type="button" data-drawer-close>取消</button></form>`))
	})
	mux.HandleFunc("POST /admin/articles/update", func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<div role="alert" data-ui-error>无权保存文章</div>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	// SEO 抽屉打开 → 关闭，零 POST
	if _, err := browser.Eval[string](s, `document.querySelector('[data-drawer-src*="/admin/articles/seo/drawer"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer-body]').textContent.indexOf('SEO 评分模拟片段') >= 0`, 5*time.Second); err != nil {
		t.Fatalf("SEO 抽屉未加载: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('[data-drawer-body] [data-drawer-close]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer]').hidden === true`, 5*time.Second); err != nil {
		t.Fatalf("SEO 抽屉未关闭: %v", err)
	}

	// 新建分类抽屉打开 → 取消，零 POST
	if _, err := browser.Eval[string](s, `document.querySelector('[data-drawer-src*="/admin/article-categories/new"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer-body]').textContent.indexOf('新建分类模拟抽屉') >= 0`, 5*time.Second); err != nil {
		t.Fatalf("分类抽屉未加载: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('[data-drawer-body] [data-drawer-close]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer]').hidden === true`, 5*time.Second); err != nil {
		t.Fatalf("分类抽屉未关闭: %v", err)
	}
	if seoLoads.Load() != 1 || catLoads.Load() != 1 || posts.Load() != 0 {
		t.Fatalf("抽屉加载异常 seo=%d cat=%d posts=%d", seoLoads.Load(), catLoads.Load(), posts.Load())
	}

	// 403 保存失败保留已编辑标题
	if err := s.WaitFor(`(() => { const b = document.querySelector('button[form="article-form"]'); return !!b && !b.hidden && !b.disabled; })()`, 5*time.Second); err != nil {
		t.Fatalf("保存按钮未启用: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('#article-title').value = '403保留标题'; document.querySelector('button[form="article-form"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	waitHits(t, &posts, 1)
	if err := s.WaitFor(`(() => { const st = document.querySelector('#article-form [data-write-status]'); return !!st && !st.hidden && st.textContent.indexOf('无权保存文章') >= 0; })()`, 5*time.Second); err != nil {
		t.Fatalf("403 错误区未显示: %v", err)
	}
	kept, err := browser.Eval[string](s, `document.querySelector('#article-title').value`)
	if err != nil || kept != "403保留标题" {
		t.Fatalf("403 后标题未保留: %q %v", kept, err)
	}

	// 无权限页面不输出两个抽屉入口
	if err := s.Navigate(srv.URL + "/denied"); err != nil {
		t.Fatal(err)
	}
	hasDenied, err := browser.Eval[bool](s, `!!document.querySelector('[data-drawer-src*="/admin/articles/seo/drawer"], [data-drawer-src*="/admin/article-categories/new"]')`)
	if err != nil || hasDenied {
		t.Fatalf("无权限时仍输出抽屉触发器: %v %v", hasDenied, err)
	}
	assertNoRuntimeIssues(t, s)
}

func batch1BlocksData(canDel, canBulk bool, empty bool) map[string]any {
	now := utils.NewJSONTime(time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local))
	headers := []map[string]any{}
	blocks := []map[string]any{}
	if !empty {
		headers = []map[string]any{{"ID": "b1", "ProjectID": "p1", "Name": "站点页眉", "Kind": "header", "ReuseMode": "global", "UpdatedAt": now, "RefCount": int64(1)}}
		blocks = []map[string]any{{"ID": "b2", "ProjectID": "p1", "Name": "商品卡", "Kind": "block", "ReuseMode": "template", "UpdatedAt": now, "RefCount": int64(0)}}
	}
	return map[string]any{
		"lang":            "zh-CN",
		"title":           "全局块",
		"menu":            "pages",
		"csrf_token":      "tok",
		"SelectedProject": "p1",
		"Projects":        []map[string]any{{"ID": "p1", "Name": "官网"}},
		"Headers":         headers,
		"Footers":         []map[string]any{},
		"Blocks":          blocks,
		"canAccess": func(path string, methods ...string) bool {
			switch path {
			case "/api/block/delete":
				return canDel
			case "/api/block/bulk-delete":
				return canBulk
			case "/api/block/list":
				return true
			}
			return false
		},
		"resource": func(path, method string) *pageview.Resource {
			if (path == "/api/block/delete" && canDel) || (path == "/api/block/bulk-delete" && canBulk) {
				return &pageview.Resource{URL: path, Title: "区块"}
			}
			return nil
		},
	}
}

func TestBatch1BlocksRowActionBrowser(t *testing.T) {
	page := renderAdminPage(t, "block/blocks.html", batch1BlocksData(true, true, false))
	roPage := renderAdminPage(t, "block/blocks.html", batch1BlocksData(false, false, false))
	emptyPage := renderAdminPage(t, "block/blocks.html", batch1BlocksData(true, true, true))

	var delHits atomic.Int32
	var lastID atomic.Value
	var reject atomic.Bool
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("GET /ro", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(roPage))
	})
	mux.HandleFunc("GET /empty", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(emptyPage))
	})
	mux.HandleFunc("POST /api/block/delete", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		delHits.Add(1)
		lastID.Store(r.PostForm.Get("id"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if reject.Load() {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<div role="alert" data-ui-error>无权删除区块</div>`))
			return
		}
		_, _ = w.Write([]byte(`<p role="status">已删除</p>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	// 按钮归属唯一表单 + 全选 FormData
	formCheck, err := browser.Eval[bool](s, `(() => {
		const b1 = document.querySelector('button[form="block-del-b1"]');
		const b2 = document.querySelector('button[form="block-del-b2"]');
		if (!b1 || !b2 || b1.form !== document.getElementById('block-del-b1') || b2.form !== document.getElementById('block-del-b2')) return false;
		const all = document.querySelector('[data-check-all]');
		if (!all) return false;
		all.click();
		const bulkForm = document.querySelector('form[action="/api/block/bulk-delete"]');
		const ids = new FormData(bulkForm).getAll('ids');
		return ids.length === 2 && ids.includes('b1') && ids.includes('b2');
	})()`)
	if err != nil || !formCheck {
		t.Fatalf("行删除按钮归属或全选 FormData 校验失败: %v %v", formCheck, err)
	}

	// 取消确认（点击真实 <dialog class="wb-confirm"> 取消按钮）→ 零 POST
	if _, err := browser.Eval[string](s, `document.querySelector('button[form="block-del-b1"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`(() => { const d = document.querySelector('dialog.wb-confirm'); return !!d && d.open; })()`, 5*time.Second); err != nil {
		t.Fatalf("确认框未打开: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('dialog.wb-confirm .wb-confirm-cancel').click(); ''`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if delHits.Load() != 0 {
		t.Fatalf("取消删除确认后仍发起了 %d 次请求", delHits.Load())
	}

	// 403 拒绝不刷新并展示错误（点击真实确认框确定按钮）
	reject.Store(true)
	if _, err := browser.Eval[string](s, `document.querySelector('button[form="block-del-b1"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`(() => { const d = document.querySelector('dialog.wb-confirm'); return !!d && d.open; })()`, 5*time.Second); err != nil {
		t.Fatalf("确认框未再次打开: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('dialog.wb-confirm .wb-confirm-ok').click(); ''`); err != nil {
		t.Fatal(err)
	}
	waitHits(t, &delHits, 1)
	if id, _ := lastID.Load().(string); id != "b1" {
		t.Fatalf("提交 ID 错误: %q", id)
	}
	if err := s.WaitFor(`(() => {
		const f = document.getElementById('block-del-b1');
		if (!f || !f.classList.contains('hidden-form')) return false;
		const inner = f.querySelector('[data-write-status]');
		if (inner && inner.textContent.trim() !== '') return false;
		const host = f.closest('[data-write-host]');
		const st = host && Array.from(host.querySelectorAll('[data-write-status]')).find(el => !el.closest('form'));
		return !!st && !st.hidden && st.textContent.indexOf('无权删除区块') >= 0;
	})()`, 5*time.Second); err != nil {
		t.Fatalf("403 错误未落入宿主外置错误区（或落入了隐藏表单内部）: %v", err)
	}

	// 只读无删除按钮、无删除表单、无批量栏
	if err := s.Navigate(srv.URL + "/ro"); err != nil {
		t.Fatal(err)
	}
	roOK, err := browser.Eval[bool](s, `!document.querySelector('button[form^="block-del-"], form[id^="block-del-"], [data-check-all]')`)
	if err != nil || !roOK {
		t.Fatalf("只读权限下仍输出删除或批量控件: %v %v", roOK, err)
	}

	// 空表仍保留表头
	if err := s.Navigate(srv.URL + "/empty"); err != nil {
		t.Fatal(err)
	}
	emptyOK, err := browser.Eval[bool](s, `document.querySelectorAll('table thead th').length === 6 && document.body.textContent.indexOf('还没有全局块') >= 0`)
	if err != nil || !emptyOK {
		t.Fatalf("空表未保留表头或缺少空态: %v %v", emptyOK, err)
	}
	assertNoRuntimeIssues(t, s)
}
