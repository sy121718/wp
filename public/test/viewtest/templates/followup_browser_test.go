//go:build uitest

package templates

import (
	"github.com/chromedp/chromedp"
	"go_wp/pkg/test/browser"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func followupEnglishPage(t *testing.T, name string, data map[string]any) string {
	t.Helper()
	enT := func(key, fallback string) string { return "EN[" + key + "]" }
	data["t"] = enT
	out, err := render(t, groupDSet(t), name, data, RenderScope{
		Lang: "en-US", Translate: enT,
		TranslateArgs:  func(k, f string, _ []string) string { return enT(k, f) },
		TranslateNamed: func(k, f string, _ map[string]any) string { return enT(k, f) },
	})
	if err != nil {
		t.Fatalf("英文渲染 %s 失败: %v", name, err)
	}
	return out
}

func waitHits(t *testing.T, hits *atomic.Int32, n int32) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for hits.Load() < n && time.Now().Before(deadline) {
		time.Sleep(30 * time.Millisecond)
	}
	if got := hits.Load(); got != n {
		t.Fatalf("请求计数 %d，期望 %d", got, n)
	}
}

func TestFollowupReviewPageBrowser(t *testing.T) {
	approvals := []map[string]any{{"ID": "ap1", "Operation": "product.update", "Target": "spu-1", "ExpiresAt": "2026-01-01 10:00", "CanDecide": true}}
	allowAll := map[string]bool{"POST /admin/ai/review/approval": true, "POST /admin/ai/review/verdict": true}
	page := renderAdminPage(t, "ai/review.html", aiReviewProbeData(allowAll, approvals, nil, nil))
	enPage := followupEnglishPage(t, "admin/ai/review.html", aiReviewProbeData(allowAll, approvals, nil, nil))

	var hits atomic.Int32
	var lastBody atomic.Value
	var reject atomic.Bool
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("GET /en", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(enPage))
	})
	mux.HandleFunc("POST /admin/ai/review/approval", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		hits.Add(1)
		lastBody.Store(r.PostForm.Encode())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if reject.Load() {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<div role="alert" data-ui-error>没有权限执行审批</div>`))
			return
		}
		_, _ = w.Write([]byte(`<p role="status">审批已通过</p>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}

	// 成功只提交一次：填审批说明 → 点「通过」，服务端只收到一次 POST。
	issue, err := browser.Eval[string](s, `(() => {
		const f = document.querySelector('form[action="/admin/ai/review/approval"]');
		if (!f) return 'missing-form';
		f.querySelector('input[name="note"]').value = '第一次通过';
		f.querySelector('button[value="approved"]').click();
		return '';
	})()`)
	if err != nil || issue != "" {
		t.Fatalf("审批提交失败 %s %v", issue, err)
	}
	waitHits(t, &hits, 1)
	if body, _ := lastBody.Load().(string); !strings.Contains(body, "decision=approved") || !strings.Contains(body, "note=") {
		t.Fatalf("审批表单提交键值错误: %s", body)
	}
	time.Sleep(400 * time.Millisecond)
	if got := hits.Load(); got != 1 {
		t.Fatalf("成功后重复提交：请求计数 %d", got)
	}

	// 403 保留输入：服务端返回权限错误片段，说明文本仍在输入框里，错误区展示服务端文案。
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	reject.Store(true)
	issue, err = browser.Eval[string](s, `(() => {
		const f = document.querySelector('form[action="/admin/ai/review/approval"]');
		if (!f) return 'missing-form';
		f.querySelector('input[name="note"]').value = '错误保留';
		f.querySelector('button[value="rejected"]').click();
		return '';
	})()`)
	if err != nil || issue != "" {
		t.Fatalf("403 提交失败 %s %v", issue, err)
	}
	waitHits(t, &hits, 2)
	if err := s.WaitFor(`(() => { const f = document.querySelector('form[action="/admin/ai/review/approval"]'); const b = f && f.querySelector('[data-write-status]'); return !!b && !b.hidden && b.textContent.indexOf('没有权限执行审批') >= 0; })()`, 5*time.Second); err != nil {
		t.Fatalf("403 错误区未展示服务端文案: %v", err)
	}
	kept, err := browser.Eval[string](s, `document.querySelector('form[action="/admin/ai/review/approval"] input[name="note"]').value`)
	if err != nil || kept != "错误保留" {
		t.Fatalf("403 后输入被清空: %q %v", kept, err)
	}

	// 窄屏（390）：表格容器不超出视口，审批按钮可见可点。
	if err := s.Do(chromedp.EmulateViewport(390, 844)); err != nil {
		t.Fatal(err)
	}
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	narrow, err := browser.Eval[bool](s, `(() => {
		const w = document.querySelector('table').closest('.table-wrap');
		const btn = document.querySelector('form[action="/admin/ai/review/approval"] button[value="approved"]');
		return !!w && !!btn && w.getBoundingClientRect().right <= window.innerWidth + 1 && btn.getBoundingClientRect().width > 0;
	})()`)
	if err != nil || !narrow {
		t.Fatalf("窄屏布局异常: %v %v", narrow, err)
	}

	// 英文：页面标题与徽标走请求语言。
	if err := s.Navigate(srv.URL + "/en"); err != nil {
		t.Fatal(err)
	}
	enTitle, err := browser.Eval[string](s, `document.title`)
	if err != nil || !strings.Contains(enTitle, "EN[aiReviewTitle]") {
		t.Fatalf("英文标题未切换: %q %v", enTitle, err)
	}
	enBody, err := browser.Eval[string](s, `document.body.textContent`)
	if err != nil || !strings.Contains(enBody, "EN[aiVerdictPass]") && !strings.Contains(enBody, "EN[aiApprovals]") {
		t.Fatalf("英文页面缺少译文: %v", err)
	}
	assertNoRuntimeIssues(t, s)
}

func TestFollowupArticleCategoriesBrowserDrawerCancel(t *testing.T) {
	rows := []map[string]any{{"ID": "cat-1", "Title": "行业资讯", "ProjectID": "pr1", "Depth": 0, "ArchivePath": "/blog/new", "ArticleCount": 3, "Published": true}}
	allowAll := map[string]bool{"POST /api/content/create": true, "POST /api/content/update": true, "POST /api/content/delete": true}
	page := renderAdminPage(t, "content/article_categories.html", articleCategoriesProbeData(allowAll, rows))

	var drawerLoads, posts atomic.Int32
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("GET /admin/article-categories/new", func(w http.ResponseWriter, r *http.Request) {
		drawerLoads.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<form data-drawer-fragment id="fixture-drawer-form" method="post" action="/admin/article-categories/create"><input type="hidden" name="projectId" value="pr1"><p>新建分类抽屉</p><div class="form-actions"><button type="button" class="btn" data-drawer-close>取消</button><button type="submit" class="btn btn-primary">保存</button></div></form>`))
	})
	mux.HandleFunc("POST /admin/article-categories/create", func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}

	// 打开抽屉（页面上的 x-drawer-trigger 入口）→ 取消 → 抽屉关闭，全程零 POST。
	issue, err := browser.Eval[string](s, `(() => {
		const btn = document.querySelector('[data-drawer-src*="/admin/article-categories/new"]');
		if (!btn) return 'missing-trigger';
		btn.click();
		return '';
	})()`)
	if err != nil || issue != "" {
		t.Fatalf("打开抽屉失败 %s %v", issue, err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer-body]').textContent.indexOf('新建分类抽屉') >= 0`, 5*time.Second); err != nil {
		t.Fatalf("抽屉内容未加载: %v", err)
	}
	issue, err = browser.Eval[string](s, `(() => {
		const c = document.querySelector('[data-drawer-body] [data-drawer-close]');
		if (!c) return 'missing-cancel';
		c.click();
		return '';
	})()`)
	if err != nil || issue != "" {
		t.Fatalf("取消抽屉失败 %s %v", issue, err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer]').hidden === true`, 5*time.Second); err != nil {
		t.Fatalf("抽屉未关闭: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if drawerLoads.Load() != 1 || posts.Load() != 0 {
		t.Fatalf("抽屉加载 %d 次、POST %d 次（取消应零提交）", drawerLoads.Load(), posts.Load())
	}

	// 筛选重置链接沿用 projectId（x-filter-reset 的 href 与页面筛选一致）。
	href, err := browser.Eval[string](s, `document.querySelector('a[data-filter-reset]').getAttribute('href')`)
	if err != nil || !strings.HasPrefix(href, "/admin/article-categories?") || !strings.Contains(href, "projectId=pr1") {
		t.Fatalf("筛选重置链接错误: %q %v", href, err)
	}
	// 窄屏：表格容器不超出视口。
	if err := s.Do(chromedp.EmulateViewport(390, 844)); err != nil {
		t.Fatal(err)
	}
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	narrow, err := browser.Eval[bool](s, `(() => {
		const w = document.querySelector('table').closest('.table-wrap');
		return !!w && w.getBoundingClientRect().right <= window.innerWidth + 1;
	})()`)
	if err != nil || !narrow {
		t.Fatalf("窄屏布局异常: %v %v", narrow, err)
	}
	assertNoRuntimeIssues(t, s)
}

func TestFollowupWarehouseOverviewBrowser(t *testing.T) {
	page := renderAdminPage(t, "overview/warehouse_overview.html", warehouseOverviewProbeData())
	enPage := followupEnglishPage(t, "admin/overview/warehouse_overview.html", warehouseOverviewProbeData())

	var resets atomic.Int32
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("GET /en", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(enPage))
	})
	mux.HandleFunc("GET /admin/inventory/overview", func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); len(q) != 1 || len(q["project"]) != 1 || q.Get("project") != "pr1" {
			t.Errorf("仓库重置应只保留当前工程，收到 %v", q)
		}
		resets.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}

	ok, err := browser.Eval[string](s, `(() => {
		const from = document.getElementById('whov-from'), to = document.getElementById('whov-to');
		if (!from || !to) return 'no-input';
		const lf = from.labels && from.labels[0] ? from.labels[0].textContent.trim() : '';
		const lt = to.labels && to.labels[0] ? to.labels[0].textContent.trim() : '';
		if (lf !== '开始日期' || lt !== '结束日期') return 'labels:' + lf + '|' + lt;
		const range = from.closest('[data-wb-daterange]');
		if (!range || !to.closest('[data-wb-daterange]')) return 'no-range';
		if (from.value !== '2026-01-01' || to.value !== '2026-01-31') return 'values:' + from.value + '|' + to.value;
		if (!range.querySelector('[data-wb-preset-value]')) return 'no-preset';
		return '';
	})()`)
	if err != nil || ok != "" {
		t.Fatalf("日期区间/读屏标签校验失败: %q %v", ok, err)
	}

	// 重置日期时保留当前工程。
	issue, err := browser.Eval[string](s, `(() => {
		const a = document.querySelector('form.filter-fields a[data-filter-reset]');
		if (!a) return 'missing-reset';
		a.click();
		return '';
	})()`)
	if err != nil || issue != "" {
		t.Fatalf("重置点击失败 %s %v", issue, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for resets.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(30 * time.Millisecond)
	}
	if resets.Load() != 1 {
		t.Fatalf("重置未导航到概览地址，请求 %d", resets.Load())
	}

	// 窄屏（390）：筛选表单不溢出视口。
	if err := s.Do(chromedp.EmulateViewport(390, 844)); err != nil {
		t.Fatal(err)
	}
	if err := s.Navigate(srv.URL + "/page"); err != nil {
		t.Fatal(err)
	}
	narrow, err := browser.Eval[bool](s, `(() => {
		const f = document.querySelector('form.filter-fields');
		if (!f) return false;
		return f.getBoundingClientRect().right <= window.innerWidth + 1;
	})()`)
	if err != nil || !narrow {
		t.Fatalf("窄屏筛选栏溢出: %v %v", narrow, err)
	}

	// 英文：标题走请求语言。
	if err := s.Navigate(srv.URL + "/en"); err != nil {
		t.Fatal(err)
	}
	enTitle, err := browser.Eval[string](s, `document.title`)
	if err != nil || !strings.Contains(enTitle, "EN[ovWhTitle]") {
		t.Fatalf("英文标题未切换: %q %v", enTitle, err)
	}
	assertNoRuntimeIssues(t, s)
}
