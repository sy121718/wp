//go:build uitest

package templates

import (
	"fmt"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	"go_wp/pkg/test/browser"
	pageview "go_wp/pkg/view"
	engine "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestXActionDangerConfirmSafetyBrowser 覆盖 X06 危险确认空串/空白/缺失/原生仅 data-confirm-danger/
// t:confirm/外部按钮/键盘/requestSubmit：确认前与取消后零请求，明确确认后恰好一次，保留 CSRF 与国际化文案。
func TestXActionDangerConfirmSafetyBrowser(t *testing.T) {
	const tplSrc = `<!doctype html>
<html lang="zh-CN" data-theme="light">
<head>
  <meta charset="utf-8">
  <meta name="csrf-token" content="tok-dng">
  <link rel="stylesheet" href="/static/css/theme.min.css">
  <link rel="stylesheet" href="/static/css/ui.min.css">
</head>
<body>
  <div data-request-progress hidden data-msg-error="请求失败" data-msg-network="网络错误"></div>
  <section data-write-host>
    <p id="dng-status" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-empty" form="f-empty" class="btn btn-sm btn-danger">删空</button>
    <button type="submit" id="btn-space" form="f-space" class="btn btn-sm btn-danger">删空白</button>
    <button type="submit" id="btn-miss" form="f-miss" class="btn btn-sm btn-danger">删缺失</button>
    <button type="submit" id="btn-t" form="f-t" class="btn btn-sm btn-danger">删译文</button>
    <button type="submit" id="btn-raw" form="f-raw" class="btn btn-sm btn-danger">删裸属性</button>
    <form x-action method="post" id="f-empty" action="/api/del" hidden :confirm=".Empty" danger><input type="hidden" name="id" value="empty"></form>
    <form x-action method="post" id="f-space" action="/api/del" hidden :confirm=".Space" danger><input type="hidden" name="id" value="space"></form>
    <form x-action method="post" id="f-miss" action="/api/del" hidden :confirm=".Missing" danger><input type="hidden" name="id" value="miss"></form>
    <form x-action method="post" id="f-t" action="/api/del" hidden t:confirm="kDel|确定移除该项？" danger><input type="hidden" name="id" value="tkey"></form>
    <form data-write method="post" id="f-raw" class="hidden-form" action="/api/del" data-write-target="result" data-write-swap="innerHTML" data-confirm-danger>
      <input type="hidden" name="csrf_token" value="tok-dng">
      <input type="hidden" name="id" value="raw">
      <span data-write-result hidden></span>
    </form>
  </section>
  <script src="/static/js/ui/admin-ui.bundle.min.js" defer></script>
</body>
</html>`

	set := viewjet.NewJetSetFromLoader(viewjet.NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("danger_safety.html", tplSrc)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} })
	vars.Set("t", func(key, fb string, _ ...any) string {
		if key == "uiDangerAsk" {
			return "此操作具有风险且不可恢复，确定继续吗？"
		}
		if key == "kDel" {
			return "Translated delete confirm?"
		}
		return fb
	})
	vars.Set("csrf_token", "tok-dng")
	var pageBuf strings.Builder
	if err := tpl.Execute(&pageBuf, vars, map[string]any{"Empty": "", "Space": "   \t ", "Missing": nil, "csrf_token": "tok-dng"}); err != nil {
		t.Fatal(err)
	}
	pageHTML := pageBuf.String()

	var mu sync.Mutex
	var hits []string
	count := func(want string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, h := range hits {
			if h == want {
				n++
			}
		}
		return n
	}

	staticFS, err := EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(staticFS)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(pageHTML))
	})
	mux.HandleFunc("/api/del", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = r.ParseForm()
		id := r.PostFormValue("id")
		csrf := r.Header.Get("X-CSRF-Token")
		mu.Lock()
		hits = append(hits, id+":"+csrf)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		_, _ = fmt.Fprintf(w, `{"code":200,"message":"已删除:%s"}`, id)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.getElementById('btn-empty')`, 3*time.Second); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		trigger string
		formID  string
		id      string
		wantMsg string
	}{
		{"empty-click", "click", "f-empty", "empty", "此操作具有风险且不可恢复，确定继续吗？"},
		{"space-enter", "enter", "f-space", "space", "此操作具有风险且不可恢复，确定继续吗？"},
		{"missing-requestSubmit", "requestSubmit", "f-miss", "miss", "此操作具有风险且不可恢复，确定继续吗？"},
		{"t-confirm-click", "click", "f-t", "tkey", "Translated delete confirm?"},
		{"raw-danger-only-click", "click", "f-raw", "raw", "此操作具有风险，确定继续吗？"},
	}

	for _, tc := range cases {
		btnID := "#btn-" + strings.TrimPrefix(tc.formID, "f-")
		trigger := func() {
			switch tc.trigger {
			case "click":
				if err := s.Click(btnID, 3*time.Second); err != nil {
					t.Fatal(tc.name, err)
				}
			case "enter":
				if err := s.Do(chromedp.Focus(chromedp.CSS(btnID)), chromedp.KeyEvent(kb.Enter)); err != nil {
					t.Fatal(tc.name, err)
				}
			case "requestSubmit":
				if _, err := browser.Eval[bool](s, fmt.Sprintf(`document.getElementById(%q).requestSubmit(); true`, tc.formID)); err != nil {
					t.Fatal(tc.name, err)
				}
			}
		}

		// 1) 首次触发：必须弹危险确认，请求数为 0，取消后仍为 0。
		trigger()
		if err := s.WaitFor(`document.querySelector('.wb-confirm')?.open === true && document.querySelector('.wb-confirm-ok').classList.contains('btn-danger')`, 3*time.Second); err != nil {
			t.Fatalf("%s 未弹出危险确认框（严禁静默放行）: %v", tc.name, err)
		}
		gotMsg, _ := browser.Eval[string](s, `document.querySelector('.wb-confirm-msg').textContent.trim()`)
		if !strings.Contains(gotMsg, tc.wantMsg) {
			t.Fatalf("%s 确认文案不符合预期: got %q want contains %q", tc.name, gotMsg, tc.wantMsg)
		}
		if n := count(tc.id + ":tok-dng"); n != 0 {
			t.Fatalf("%s 确认前不得发送请求，实际 %d", tc.name, n)
		}
		if err := s.Click(".wb-confirm-cancel", 3*time.Second); err != nil {
			t.Fatal(tc.name, err)
		}
		if err := s.WaitFor(`document.querySelector('.wb-confirm')?.open === false`, 3*time.Second); err != nil {
			t.Fatal(tc.name, err)
		}
		if n := count(tc.id + ":tok-dng"); n != 0 {
			t.Fatalf("%s 取消后不得发送请求，实际 %d", tc.name, n)
		}

		// 2) 再次触发并明确确认：恰好 1 次 POST 且带 CSRF。
		trigger()
		if err := s.WaitFor(`document.querySelector('.wb-confirm')?.open === true`, 3*time.Second); err != nil {
			t.Fatal(tc.name, err)
		}
		if err := s.Click(".wb-confirm-ok", 3*time.Second); err != nil {
			t.Fatal(tc.name, err)
		}
		if err := s.WaitFor(fmt.Sprintf(`document.body.textContent.includes('已删除:%s') || document.querySelectorAll('.wb-confirm[open]').length === 0`, tc.id), 3*time.Second); err != nil {
			t.Fatal(tc.name, err)
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) && count(tc.id+":tok-dng") < 1 {
			time.Sleep(20 * time.Millisecond)
		}
		if n := count(tc.id + ":tok-dng"); n != 1 {
			t.Fatalf("%s 确认后应恰好提交 1 次且带 CSRF，实际 %d", tc.name, n)
		}
	}
}

// TestXActionSharedHostFeedbackRaceBrowser 使用真实可控请求闸门验证 X09 共享宿主反馈区乱序竞态：
// 1) b1 先发阻塞 403，b2 后发先回 422，再放行 b1 → 状态区不得变回 b1，且两笔各提交 1 次；
// 2) b1 先发阻塞 200 HTML 交换，b2 后发先回 422，再放行 b1 → b1 自身 result 正常交换、共享状态区不被清空；
// 3) b1 先发异步网络失败晚到，b2 后发先回 422 → 状态区保持 b2；
// 4) 换宿主重挂后旧响应到达 → 不更新旧/新宿主；
// 5) 独立宿主双表单 → 互不干扰。
func TestXActionSharedHostFeedbackRaceBrowser(t *testing.T) {
	const tplSrc = `<!doctype html>
<html lang="zh-CN" data-theme="light">
<head>
  <meta charset="utf-8">
  <meta name="csrf-token" content="tok-race">
  <link rel="stylesheet" href="/static/css/theme.min.css">
  <link rel="stylesheet" href="/static/css/ui.min.css">
</head>
<body>
  <div data-request-progress hidden data-msg-error="请求失败" data-msg-network="网络错误"></div>

  <section id="host-a" data-write-host>
    <p id="status-a" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-b1" form="f-b1" class="btn btn-sm">B1</button>
    <button type="submit" id="btn-b2" form="f-b2" class="btn btn-sm">B2</button>
    <form x-action method="post" id="f-b1" action="/api/race-a" hidden><input type="hidden" name="id" value="b1"></form>
    <form x-action method="post" id="f-b2" action="/api/race-a" hidden><input type="hidden" name="id" value="b2"></form>
  </section>

  <section id="host-swap" data-write-host>
    <p id="status-swap" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-s1" form="f-s1" class="btn btn-sm">S1</button>
    <button type="submit" id="btn-s2" form="f-s2" class="btn btn-sm">S2</button>
    <form x-action method="post" id="f-s1" action="/api/race-swap" hidden><input type="hidden" name="id" value="s1"></form>
    <form x-action method="post" id="f-s2" action="/api/race-swap" hidden><input type="hidden" name="id" value="s2"></form>
  </section>

  <section id="host-net" data-write-host>
    <p id="status-net" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-n1" form="f-n1" class="btn btn-sm">N1</button>
    <button type="submit" id="btn-n2" form="f-n2" class="btn btn-sm">N2</button>
    <form x-action method="post" id="f-n1" action="/api/race-net" hidden><input type="hidden" name="id" value="n1"></form>
    <form x-action method="post" id="f-n2" action="/api/race-net" hidden><input type="hidden" name="id" value="n2"></form>
  </section>

  <section id="host-ind-1" data-write-host>
    <p id="status-ind-1" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-ind-1" form="f-ind-1" class="btn btn-sm">I1</button>
    <form x-action method="post" id="f-ind-1" action="/api/ind" hidden><input type="hidden" name="id" value="i1"></form>
  </section>
  <section id="host-ind-2" data-write-host>
    <p id="status-ind-2" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-ind-2" form="f-ind-2" class="btn btn-sm">I2</button>
    <form x-action method="post" id="f-ind-2" action="/api/ind" hidden><input type="hidden" name="id" value="i2"></form>
  </section>

  <section id="host-move-1" data-write-host>
    <p id="status-move-1" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-m1" form="f-m1" class="btn btn-sm">M1</button>
    <form x-action method="post" id="f-m1" action="/api/race-move" hidden><input type="hidden" name="id" value="m1"></form>
  </section>
  <section id="host-move-2" data-write-host>
    <p id="status-move-2" data-write-status role="status" hidden></p>
  </section>

  <script src="/static/js/ui/admin-ui.bundle.min.js" defer></script>
</body>
</html>`

	set := viewjet.NewJetSetFromLoader(viewjet.NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("shared_race.html", tplSrc)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} })
	vars.Set("t", func(_, fb string, _ ...any) string { return fb })
	vars.Set("csrf_token", "tok-race")
	var pageBuf strings.Builder
	if err := tpl.Execute(&pageBuf, vars, map[string]any{"csrf_token": "tok-race"}); err != nil {
		t.Fatal(err)
	}
	pageHTML := pageBuf.String()

	var n1Once sync.Once
	var b1Once sync.Once
	var s1Once sync.Once
	var m1Once sync.Once
	b1Entered := make(chan struct{})
	b1Release := make(chan struct{})
	s1Entered := make(chan struct{})
	s1Release := make(chan struct{})
	n1Entered := make(chan struct{})
	n1Release := make(chan struct{})
	m1Entered := make(chan struct{})
	m1Release := make(chan struct{})

	var mu sync.Mutex
	counts := map[string]int{}
	bump := func(k string) {
		mu.Lock()
		counts[k]++
		mu.Unlock()
	}
	getCount := func(k string) int {
		mu.Lock()
		defer mu.Unlock()
		return counts[k]
	}

	staticFS, err := EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(staticFS)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(pageHTML))
	})
	mux.HandleFunc("/api/race-a", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		id := r.PostFormValue("id")
		bump(id)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		if id == "b1" {
			b1Once.Do(func() { close(b1Entered) })
			<-b1Release
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":403,"message":"B1无权限"}`))
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"code":422,"message":"B2校验失败"}`))
	})
	mux.HandleFunc("/api/race-swap", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		id := r.PostFormValue("id")
		bump(id)
		if id == "s1" {
			s1Once.Do(func() { close(s1Entered) })
			<-s1Release
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<span data-s1-ok>S1已更新</span>`))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"code":422,"message":"S2校验失败"}`))
	})
	mux.HandleFunc("/api/race-net", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		id := r.PostFormValue("id")
		bump(id)
		if id == "n1" {
			n1Once.Do(func() { close(n1Entered) })
			<-n1Release
			// 返回截断响应触发 fetch 网络/读取失败分支（避免 HTTP/1.1 栈透明重放 TCP RESET）。
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Length", "999")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"truncated":`))
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"code":422,"message":"N2校验失败"}`))
	})
	mux.HandleFunc("/api/race-move", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		id := r.PostFormValue("id")
		bump(id)
		m1Once.Do(func() { close(m1Entered) })
		<-m1Release
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":403,"message":"M1过期拒绝"}`))
	})
	// 首条错误反馈会撑高宿主。等待第二个点击真正到达后再释放首条响应，
	// 避免 Chrome 在定位第二个按钮和派发鼠标事件之间发生重排。
	var independentOnce sync.Once
	secondEntered := make(chan struct{})
	mux.HandleFunc("/api/ind", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		id := r.PostFormValue("id")
		bump(id)
		if id == "i2" {
			independentOnce.Do(func() { close(secondEntered) })
		} else {
			select {
			case <-secondEntered:
			case <-r.Context().Done():
				return
			case <-time.After(4 * time.Second):
				http.Error(w, "独立宿主第二次点击未到达", http.StatusRequestTimeout)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = fmt.Fprintf(w, `{"code":422,"message":"独立:%s"}`, id)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.getElementById('btn-b1')`, 3*time.Second); err != nil {
		t.Fatal(err)
	}

	// 场景 1：旧失败晚到不得覆盖新提示，且两笔各提交一次
	if err := s.Click("#btn-b1", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b1Entered:
	case <-time.After(3 * time.Second):
		t.Fatal("b1 未到达服务端闸门")
	}
	if err := s.Click("#btn-b2", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('status-a').textContent.includes('B2校验失败')`, 3*time.Second); err != nil {
		t.Fatal("b2 422 未先显示:", err)
	}
	close(b1Release)
	if err := s.WaitFor(`!document.getElementById('btn-b1').disabled`, 3*time.Second); err != nil {
		t.Fatal("b1 未完成:", err)
	}
	// 等待微任务刷新后再断言
	time.Sleep(50 * time.Millisecond)
	if got, _ := browser.Eval[string](s, `document.getElementById('status-a').textContent.trim()`); !strings.Contains(got, "B2校验失败") {
		t.Fatalf("X09 旧失败 b1(403) 错误覆盖了新提示 b2(422): %q", got)
	}
	if getCount("b1") != 1 || getCount("b2") != 1 {
		t.Fatalf("X09 两次写入应各提交 1 次，实际 b1=%d b2=%d", getCount("b1"), getCount("b2"))
	}

	// 场景 2：旧成功晚到，s1 自身 result 正常交换，但共享状态区不被清空
	if err := s.Click("#btn-s1", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s1Entered:
	case <-time.After(3 * time.Second):
		t.Fatal("s1 未到达闸门")
	}
	if err := s.Click("#btn-s2", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('status-swap').textContent.includes('S2校验失败')`, 3*time.Second); err != nil {
		t.Fatal("s2 422 未显示:", err)
	}
	close(s1Release)
	if err := s.WaitFor(`!document.getElementById('btn-s1').disabled && !!document.querySelector('#f-s1 [data-s1-ok]')`, 3*time.Second); err != nil {
		t.Fatal("X09 旧成功 s1 的独立业务结果不应被吞掉:", err)
	}
	if got, _ := browser.Eval[string](s, `document.getElementById('status-swap').textContent.trim()`); !strings.Contains(got, "S2校验失败") {
		t.Fatalf("X09 旧成功 s1 不得清空新提示 s2: %q", got)
	}

	// 场景 3：异步网络失败晚到，不得覆盖 n2
	if err := s.Click("#btn-n1", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case <-n1Entered:
	case <-time.After(3 * time.Second):
		t.Fatal("n1 未到达闸门")
	}
	if err := s.Click("#btn-n2", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('status-net').textContent.includes('N2校验失败')`, 3*time.Second); err != nil {
		t.Fatal("n2 422 未显示:", err)
	}
	close(n1Release)
	if err := s.WaitFor(`!document.getElementById('btn-n1').disabled`, 3*time.Second); err != nil {
		t.Fatal("n1 未完成:", err)
	}
	time.Sleep(50 * time.Millisecond)
	if got, _ := browser.Eval[string](s, `document.getElementById('status-net').textContent.trim()`); !strings.Contains(got, "N2校验失败") {
		t.Fatalf("X09 旧网络失败 n1 错误覆盖了新提示 n2: %q", got)
	}

	// 场景 4：换宿主重挂后旧响应到达，不得更新旧宿主或新宿主状态区
	if err := s.Click("#btn-m1", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case <-m1Entered:
	case <-time.After(3 * time.Second):
		t.Fatal("m1 未到达闸门")
	}
	if _, err := browser.Eval[bool](s, `(() => {
		const f = document.getElementById('f-m1');
		const b = document.getElementById('btn-m1');
		const oldHost = document.getElementById('host-move-1');
		const newHost = document.getElementById('host-move-2');
		newHost.append(b, f);
		oldHost.remove();
		return true;
	})()`); err != nil {
		t.Fatal(err)
	}
	close(m1Release)
	if err := s.WaitFor(`!document.getElementById('btn-m1').disabled`, 3*time.Second); err != nil {
		t.Fatal("m1 未完成:", err)
	}
	time.Sleep(50 * time.Millisecond)
	if got, _ := browser.Eval[string](s, `document.getElementById('status-move-2').textContent.trim()`); got != "" {
		t.Fatalf("X09 换宿主重挂后旧响应不得污染新宿主: %q", got)
	}
	if getCount("n1") != 1 || getCount("s1") != 1 || getCount("s2") != 1 || getCount("m1") != 1 {
		t.Fatalf("X09 请求次数异常: n1=%d s1=%d s2=%d m1=%d", getCount("n1"), getCount("s1"), getCount("s2"), getCount("m1"))
	}

	// 场景 5：独立宿主互不干扰
	if err := s.Click("#btn-ind-1", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.Click("#btn-ind-2", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('status-ind-1').textContent.includes('独立:i1') && document.getElementById('status-ind-2').textContent.includes('独立:i2')`, 3*time.Second); err != nil {
		s1Txt, _ := browser.Eval[string](s, `document.getElementById('status-ind-1').textContent`)
		s2Txt, _ := browser.Eval[string](s, `document.getElementById('status-ind-2').textContent`)
		t.Fatalf("X09 独立宿主应互不干扰: i1=%d i2=%d s1=%q s2=%q err=%v", getCount("i1"), getCount("i2"), s1Txt, s2Txt, err)
	}
	if getCount("i1") != 1 || getCount("i2") != 1 {
		t.Fatalf("X09 独立宿主请求次数异常: i1=%d i2=%d", getCount("i1"), getCount("i2"))
	}
}

// TestXActionSixSampleParityBrowser 以同数据同身份对照 6 类代表性业务行操作样本
// （imbot/bots、block/blocks、mail/mail_segments、membership、inventory_reasons、knowledge/index）：
// 验证原模板与候选 x-action 在 DOM 属性、button.form 归属、FormData 字段、CSRF、失败去向与焦点上行为等价。
func TestXActionSixSampleParityBrowser(t *testing.T) {
	const parityTpl = `<!doctype html>
<html lang="zh-CN" data-theme="light">
<head>
  <meta charset="utf-8">
  <meta name="csrf-token" content="tok-par">
  <link rel="stylesheet" href="/static/css/theme.min.css">
  <link rel="stylesheet" href="/static/css/ui.min.css">
</head>
<body>
  <div data-request-progress hidden data-msg-error="请求失败" data-msg-network="网络错误"></div>

  <!-- 1. imbot/bots: 无宿主外置隐藏 -->
  <button type="submit" id="btn-imbot-orig" form="imbot-orig">原</button>
  <form data-write id="imbot-orig" method="post" action="/api/imbot/bot/delete" class="hidden-form" data-write-target="result" data-write-swap="innerHTML">
    <input type="hidden" name="csrf_token" value="tok-par"><input type="hidden" name="id" value="7"><span data-write-result hidden></span>
  </form>
  <button type="submit" id="btn-imbot-cand" form="imbot-cand">候</button>
  <form x-action method="post" id="imbot-cand" action="/api/imbot/bot/delete" hidden><input type="hidden" name="id" value="7"></form>

  <!-- 2. block/blocks: 带宿主外置隐藏 -->
  <div data-write-host id="blk-host-orig">
    <p id="blk-st-orig" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-blk-orig" form="blk-orig">原</button>
    <form id="blk-orig" class="hidden-form" data-write method="post" action="/api/block/delete" data-write-target="result" data-write-swap="innerHTML">
      <div data-write-result hidden></div><input type="hidden" name="csrf_token" value="tok-par"><input type="hidden" name="id" value="8">
    </form>
  </div>
  <div data-write-host id="blk-host-cand">
    <p id="blk-st-cand" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-blk-cand" form="blk-cand">候</button>
    <form x-action method="post" id="blk-cand" action="/api/block/delete" hidden><input type="hidden" name="id" value="8"></form>
  </div>

  <!-- 3. mail/mail_segments: 共享宿主 errorBox === target + dirty-guard -->
  <div data-write-host>
    <button type="submit" id="btn-mail-orig" form="mail-orig">原</button>
    <form data-dirty-guard id="mail-orig" data-write method="post" action="/admin/mail/segment/delete" data-write-target="#mail-res-orig" data-write-swap="innerHTML">
      <input type="hidden" name="csrf_token" value="tok-par"><input type="hidden" name="id" value="9">
    </form>
    <p id="mail-res-orig" data-write-result data-write-status role="status" hidden></p>
  </div>
  <div data-write-host>
    <button type="submit" id="btn-mail-cand" form="mail-cand">候</button>
    <form x-action method="post" id="mail-cand" action="/admin/mail/segment/delete" target="#mail-res-cand" host-status dirty-guard><input type="hidden" name="id" value="9"></form>
    <p id="mail-res-cand" data-write-result data-write-status role="status" hidden></p>
  </div>

  <!-- 4. membership: 共享宿主分离 result/status -->
  <div data-write-host>
    <button type="submit" id="btn-mem-orig" form="mem-orig">原</button>
    <form id="mem-orig" data-write method="post" action="/api/membership/tier/delete" data-write-target="#mem-res-orig" data-write-swap="innerHTML">
      <input type="hidden" name="csrf_token" value="tok-par"><input type="hidden" name="projectId" value="p1"><input type="hidden" name="tierId" value="t2">
    </form>
    <div id="mem-res-orig" data-write-result></div>
    <p id="mem-st-orig" data-write-status role="status" hidden></p>
  </div>
  <div data-write-host>
    <button type="submit" id="btn-mem-cand" form="mem-cand">候</button>
    <form x-action method="post" id="mem-cand" action="/api/membership/tier/delete" target="#mem-res-cand" host-status>
      <input type="hidden" name="projectId" value="p1"><input type="hidden" name="tierId" value="t2">
    </form>
    <div id="mem-res-cand" data-write-result></div>
    <p id="mem-st-cand" data-write-status role="status" hidden></p>
  </div>

  <!-- 5. inventory/inventory_reasons: 隐藏危险确认 -->
  <div data-write-host>
    <p id="inv-st-orig" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-inv-orig" form="inv-orig">原</button>
    <form data-write id="inv-orig" method="post" action="/admin/inventory/reason/delete" class="hidden-form" data-write-target="result" data-write-swap="innerHTML" data-confirm="删除该变动原因？" data-confirm-danger>
      <input type="hidden" name="csrf_token" value="tok-par"><input type="hidden" name="projectId" value="p1"><input type="hidden" name="id" value="3"><span data-write-result hidden></span>
    </form>
  </div>
  <div data-write-host>
    <p id="inv-st-cand" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-inv-cand" form="inv-cand">候</button>
    <form x-action method="post" id="inv-cand" action="/admin/inventory/reason/delete" hidden confirm="删除该变动原因？" danger>
      <input type="hidden" name="projectId" value="p1"><input type="hidden" name="id" value="3">
    </form>
  </div>

  <!-- 6. knowledge/index: 已保留内联 x-action -->
  <form x-action method="post" id="kb-cand" action="/admin/knowledge/documents/delete" confirm="确认删除文档？">
    <input type="hidden" name="project" value="p1"><input type="hidden" name="document_id" value="d5">
    <button type="submit" id="btn-kb-cand">删文档</button>
  </form>

  <script src="/static/js/ui/admin-ui.bundle.min.js" defer></script>
</body>
</html>`

	set := viewjet.NewJetSetFromLoader(viewjet.NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("parity.html", parityTpl)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} })
	vars.Set("t", func(_, fb string, _ ...any) string { return fb })
	vars.Set("csrf_token", "tok-par")
	var pageBuf strings.Builder
	if err := tpl.Execute(&pageBuf, vars, map[string]any{"csrf_token": "tok-par"}); err != nil {
		t.Fatal(err)
	}
	pageHTML := pageBuf.String()

	staticFS, err := EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(staticFS)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(pageHTML))
	})
	mux.HandleFunc("/admin/mail/segment/delete", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<span>已删除分群</span>`))
	})
	mux.HandleFunc("/api/block/delete", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":403,"message":"无权删除块"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.getElementById('kb-cand')`, 3*time.Second); err != nil {
		t.Fatal(err)
	}

	// 1) 对照 5 对原模板 vs 候选的表单属性、button.form、FormData、内部节点数量
	pairs := [][2]string{
		{"imbot-orig", "imbot-cand"},
		{"blk-orig", "blk-cand"},
		{"mail-orig", "mail-cand"},
		{"mem-orig", "mem-cand"},
		{"inv-orig", "inv-cand"},
	}
	for _, p := range pairs {
		orig, cand := p[0], p[1]
		eq, err := browser.Eval[string](s, fmt.Sprintf(`(() => {
			const snap = id => {
				const f = document.getElementById(id);
				const fd = Array.from(new FormData(f).entries()).sort().map(e => e[0]+'='+e[1]).join('&');
				return JSON.stringify({
					action: f.getAttribute('action'),
					method: f.getAttribute('method'),
					hidden: f.classList.contains('hidden-form'),
					swap: f.getAttribute('data-write-swap'),
					dirty: f.hasAttribute('data-dirty-guard'),
					confirm: f.getAttribute('data-confirm'),
					danger: f.hasAttribute('data-confirm-danger'),
					ownStatus: f.querySelectorAll('[data-write-status]').length,
					ownResult: f.querySelectorAll('[data-write-result]').length,
					fd,
				});
			};
			const a = snap(%q), b = snap(%q);
			return a === b ? 'OK' : ('DIFF orig=' + a + ' cand=' + b);
		})()`, orig, cand))
		if err != nil || eq != "OK" {
			t.Fatalf("样本 %s vs %s 不一致: %s %v", orig, cand, eq, err)
		}
	}

	// 2) 验证第 6 类内联样本 kb-cand 恰好 1 result + 1 status
	if ok, err := browser.Eval[bool](s, `(() => {
		const f = document.getElementById('kb-cand');
		return f.querySelectorAll('[data-write-result]').length === 1 && f.querySelectorAll('[data-write-status]').length === 1 && f.getAttribute('data-confirm') === '确认删除文档？';
	})()`); err != nil || !ok {
		t.Fatalf("knowledge 内联样本结构不符合预期: %v %v", ok, err)
	}

	// 3) 实跑行为对照：block 失败均进各自可见宿主状态区；mail 成功均保留在共享 #mail-res-* 中
	if err := s.Click("#btn-blk-orig", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.Click("#btn-blk-cand", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('blk-st-orig').textContent.includes('无权删除块') && document.getElementById('blk-st-cand').textContent.includes('无权删除块')`, 3*time.Second); err != nil {
		t.Fatalf("block 原/候失败去向不一致: %v", err)
	}
	if err := s.Click("#btn-mail-orig", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.Click("#btn-mail-cand", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('mail-res-orig').textContent.includes('已删除分群') && document.getElementById('mail-res-cand').textContent.includes('已删除分群')`, 3*time.Second); err != nil {
		t.Fatalf("mail 原/候成功去向不一致: %v", err)
	}
}

// TestXActionNestedHostFeedbackOwnershipBrowser 验证父表单内含合法独立子 [data-write-host] 与
// 子 [data-widget] 且子状态节点位于父状态节点之前时，父表单的 422、网络失败、缺目标配置错误、
// 成功清除与 result 交换均不得落入子宿主/子组件。反馈节点也可以是子宿主或组件根本身。
func TestXActionNestedHostFeedbackOwnershipBrowser(t *testing.T) {
	const pageTpl = `<!doctype html>
<html lang="zh-CN" data-theme="light">
<head>
  <meta charset="utf-8">
  <meta name="csrf-token" content="tok-nest">
  <link rel="stylesheet" href="/static/css/theme.min.css">
  <link rel="stylesheet" href="/static/css/ui.min.css">
</head>
<body>
  <div data-request-progress hidden data-msg-error="请求失败" data-msg-network="网络错误"></div>

  <button type="submit" id="btn-parent-ext" form="parent-form" class="btn btn-sm">外部提交</button>
  <form x-action method="post" id="parent-form" action="/api/parent-422">
    <div>
      <span id="host-root" data-write-host data-write-status role="status">宿主根初值</span>
      <span id="widget-root" data-widget data-write-result>组件根初值</span>
    </div>
    <div data-write-host id="child-host">
      <div class="note">子宿主说明</div>
      <span id="child-result" data-write-result>子结果初值</span>
      <span id="child-status" data-write-status role="status">子状态初值</span>
    </div>
    <div data-widget id="child-widget">
      <span id="widget-status" data-write-status role="status">组件状态初值</span>
    </div>
    <input type="hidden" name="id" value="p1">
    <button type="submit" id="btn-parent-422" formaction="/api/parent-422" formmethod="post" data-write-target="result" data-write-swap="innerHTML" class="btn btn-sm">父422</button>
    <button type="submit" id="btn-parent-net" formaction="/api/parent-net" formmethod="post" data-write-target="result" data-write-swap="innerHTML" class="btn btn-sm">父网络失败</button>
    <button type="submit" id="btn-parent-missing" formaction="/api/parent-422" formmethod="post" data-write-target="#missing-target" data-write-swap="innerHTML" class="btn btn-sm">父缺目标</button>
    <button type="submit" id="btn-parent-ok" formaction="/api/parent-ok" formmethod="post" data-write-target="result" data-write-swap="innerHTML" class="btn btn-sm">父成功</button>
  </form>

  <script src="/static/js/ui/admin-ui.bundle.min.js" defer></script>
</body>
</html>`

	set := viewjet.NewJetSetFromLoader(viewjet.NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("nested_owner.html", pageTpl)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} })
	vars.Set("t", func(_, fb string, _ ...any) string { return fb })
	vars.Set("csrf_token", "tok-nest")
	var pageBuf strings.Builder
	if err := tpl.Execute(&pageBuf, vars, map[string]any{"csrf_token": "tok-nest"}); err != nil {
		t.Fatal(err)
	}
	pageHTML := pageBuf.String()

	staticFS, err := EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(staticFS)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(pageHTML))
	})
	mux.HandleFunc("/api/parent-422", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"code":422,"message":"父表单校验失败"}`))
	})
	mux.HandleFunc("/api/parent-net", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", "999")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"truncated":`))
	})
	mux.HandleFunc("/api/parent-ok", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<span data-parent-ok>父交换结果</span>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.getElementById('parent-form')`, 3*time.Second); err != nil {
		t.Fatal(err)
	}

	checkChildrenUntouched := func(step string) {
		t.Helper()
		got, err := browser.Eval[string](s, `JSON.stringify({
			cr: document.getElementById('child-result').textContent.trim(),
			cs: document.getElementById('child-status').textContent.trim(),
			ws: document.getElementById('widget-status').textContent.trim(),
			host: document.getElementById('host-root').textContent.trim(),
			widget: document.getElementById('widget-root').textContent.trim(),
		})`)
		want := `{"cr":"子结果初值","cs":"子状态初值","ws":"组件状态初值","host":"宿主根初值","widget":"组件根初值"}`
		if err != nil || got != want {
			t.Fatalf("%s 子宿主/子组件被父表单污染: got %s want %s err=%v", step, got, want, err)
		}
	}

	// 1) 父表单 422（内部按钮）
	if err := s.Click("#btn-parent-422", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`Array.from(document.querySelectorAll('#parent-form > [data-write-status]')).some(el => el.textContent.includes('父表单校验失败'))`, 3*time.Second); err != nil {
		t.Fatalf("父表单 422 未写入自身直属状态节点: %v", err)
	}
	checkChildrenUntouched("422")

	// 2) 父表单外部提交按钮 422
	if _, err := browser.Eval[bool](s, `document.querySelector('#parent-form > [data-write-status]').textContent = ''; true`); err != nil {
		t.Fatal(err)
	}
	if err := s.Click("#btn-parent-ext", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('#parent-form > [data-write-status]').textContent.includes('父表单校验失败')`, 3*time.Second); err != nil {
		t.Fatalf("外部按钮 422 未写入父表单直属状态节点: %v", err)
	}
	checkChildrenUntouched("external-422")

	// 3) 缺目标本地配置错误（native-form.ts statusBoxOf）
	if err := s.Click("#btn-parent-missing", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('#parent-form > [data-write-status]').textContent.includes('表单配置无效')`, 3*time.Second); err != nil {
		t.Fatalf("缺目标本地错误未写入父表单直属状态节点: %v", err)
	}
	checkChildrenUntouched("missing-target")

	// 4) 网络异常
	if err := s.Click("#btn-parent-net", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('#parent-form > [data-write-status]').textContent.includes('请求失败') || document.querySelector('#parent-form > [data-write-status]').textContent.includes('网络错误')`, 3*time.Second); err != nil {
		t.Fatalf("网络异常未写入父表单直属状态节点: %v", err)
	}
	checkChildrenUntouched("network-error")

	// 5) 成功交换 result 与清除父状态节点（不触碰子结果与子状态）
	if err := s.Click("#btn-parent-ok", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.querySelector('#parent-form > [data-write-result] [data-parent-ok]') && document.querySelector('#parent-form > [data-write-status]').hidden`, 3*time.Second); err != nil {
		t.Fatalf("父表单成功交换或状态清除未落在自身节点: %v", err)
	}
	checkChildrenUntouched("success-swap")
}
