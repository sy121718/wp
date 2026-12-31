//go:build uitest

package templates

import (
	"fmt"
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

// A0 候选 x-action 公共层真实浏览器验证（X01–X09）：
// 直接通过真实 Jet 引擎渲染候选 x-action 片段，并在真实 Chromium 中验证全部 4 类场景、
// 归属冲突、危险确认无 submitter、授权剪枝与 10 轮双击竞态。
func TestXActionA0CandidateBrowser(t *testing.T) {
	const candidateTpl = `<!doctype html>
<html lang="zh-CN" data-theme="light">
<head>
  <meta charset="utf-8">
  <meta name="csrf-token" content="tok-a0">
  <link rel="stylesheet" href="/static/css/theme.min.css">
  <link rel="stylesheet" href="/static/css/ui.min.css">
</head>
<body>
  <div data-request-progress hidden data-msg-error="请求失败，请重试" data-msg-network="网络错误"></div>

  <section id="sec-inline">
    <form x-action method="post" id="inline-1" action="/api/inline"><input type="hidden" name="id" value="i1"><button type="submit" id="btn-inline-1" class="btn btn-sm">内联提交</button></form>
  </section>

  <section id="sec-blocks" data-write-host>
    <p id="blocks-status" class="form-hint" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-blk-1" form="blk-del-1" class="btn btn-sm btn-danger">删除块1</button>
    <button type="submit" id="btn-blk-2" form="blk-del-2" class="btn btn-sm btn-danger">删除块2</button>
    <form x-action method="post" id="blk-del-1" action="/api/blk/del" hidden><input type="hidden" name="id" value="b1"></form>
    <form x-action method="post" id="blk-del-2" action="/api/blk/del" hidden><input type="hidden" name="id" value="b2"></form>
  </section>

  <section id="sec-nohost">
    <button type="submit" id="btn-nh-a" form="nh-a" class="btn btn-sm">表A</button>
    <button type="submit" id="btn-nh-b" form="nh-b" class="btn btn-sm">表B</button>
    <form x-action method="post" id="nh-a" action="/api/nh/a" hidden><input type="hidden" name="id" value="a1"></form>
    <form x-action method="post" id="nh-b" action="/api/nh/b" hidden><input type="hidden" name="id" value="b1"></form>
  </section>

  <section id="sec-shared" data-write-host>
    <button type="submit" id="btn-seg-1" form="seg-del-1" class="btn btn-sm btn-danger">删分群1</button>
    <button type="submit" id="btn-seg-2" form="seg-del-2" class="btn btn-sm btn-danger">删分群2</button>
    <form x-action method="post" id="seg-del-1" action="/api/seg/del" target="#seg-res" host-status dirty-guard><input type="hidden" name="id" value="s1"></form>
    <form x-action method="post" id="seg-del-2" action="/api/seg/del" target="#seg-res" host-status dirty-guard><input type="hidden" name="id" value="s2"></form>
    <p id="seg-res" data-write-result data-write-status role="status" hidden></p>
  </section>

  <section id="sec-conflict" data-write-host>
    <p class="cand-1" data-write-status role="status" hidden></p>
    <p class="cand-2" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-ambig" form="ambig-1" class="btn btn-sm">双宿主</button>
    <form x-action method="post" id="ambig-1" action="/api/ambig" hidden><input type="hidden" name="id" value="x"></form>
  </section>

  <section id="sec-missing" data-write-host>
    <p id="missing-status" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-missing" form="missing-1" class="btn btn-sm">失效目标</button>
    <form x-action method="post" id="missing-1" action="/api/missing" target="#no-such-node" host-status><input type="hidden" name="id" value="m1"></form>
  </section>

  <section id="sec-danger" data-write-host>
    <p id="danger-status" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-danger" form="reason-del-1" class="btn btn-sm btn-danger">删原因</button>
    <form x-action method="post" id="reason-del-1" action="/api/reason/del" hidden confirm="确定删除该原因？" danger><input type="hidden" name="id" value="r1"></form>
  </section>

  <section id="sec-denied">
    <form x-action method="post" id="denied-1" action="/api/denied" hidden confirm="删？" danger><input type="hidden" name="id" value="d1"></form>
  </section>

  <section id="sec-race" data-write-host>
    <p id="race-status" data-write-status role="status" hidden></p>
    <button type="submit" id="btn-race" form="race-1" class="btn btn-sm">并发写</button>
    <form x-action method="post" id="race-1" action="/api/race" hidden><input type="hidden" name="id" value="rc1"></form>
  </section>

  <script src="/static/js/ui/admin-ui.bundle.min.js"></script>
</body>
</html>`

	set := viewjet.NewJetSetFromLoader(viewjet.NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("candidate_a0.html", candidateTpl)
	if err != nil {
		t.Fatalf("编译候选模板失败: %v", err)
	}

	var mu sync.Mutex
	var hits []string
	record := func(s string) {
		mu.Lock()
		hits = append(hits, s)
		mu.Unlock()
	}
	countPrefix := func(prefix string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, h := range hits {
			if strings.HasPrefix(h, prefix) {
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
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		vars := engine.VarMap{}
		vars.Set("resource", func(url, method string) *pageview.Resource {
			if url == "/api/denied" || method != "POST" {
				return nil
			}
			return &pageview.Resource{URL: url, Title: url}
		})
		vars.Set("csrf_token", "tok-a0")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tpl.Execute(w, vars, map[string]any{"csrf_token": "tok-a0"}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	mux.HandleFunc("POST /api/blk/del", func(w http.ResponseWriter, req *http.Request) {
		_ = req.ParseForm()
		id := req.PostFormValue("id")
		record("blk:" + id + ":" + req.Header.Get("X-CSRF-Token"))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		if id == "b1" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":403,"message":"块1无权限"}`))
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"code":422,"message":"块2被引用"}`))
	})
	mux.HandleFunc("POST /api/nh/", func(w http.ResponseWriter, req *http.Request) {
		_ = req.ParseForm()
		record("nh:" + req.PostFormValue("id"))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(fmt.Sprintf(`{"code":403,"message":"拒绝%s"}`, req.PostFormValue("id"))))
	})
	mux.HandleFunc("POST /api/seg/del", func(w http.ResponseWriter, req *http.Request) {
		_ = req.ParseForm()
		id := req.PostFormValue("id")
		record("seg:" + id)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if id == "s1" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<div data-ui-error role="alert">分群1禁止删除</div>`))
			return
		}
		_, _ = w.Write([]byte(`<span role="status">分群2已删除</span>`))
	})
	mux.HandleFunc("POST /api/ambig", func(w http.ResponseWriter, _ *http.Request) {
		record("ambig")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":403,"message":"双宿主拒绝"}`))
	})
	mux.HandleFunc("POST /api/missing", func(w http.ResponseWriter, _ *http.Request) {
		record("missing")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /api/reason/del", func(w http.ResponseWriter, req *http.Request) {
		_ = req.ParseForm()
		record("reason:" + req.PostFormValue("id") + ":" + req.Header.Get("X-CSRF-Token"))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		_, _ = w.Write([]byte(`{"code":200,"message":"已删除原因"}`))
	})
	mux.HandleFunc("POST /api/denied", func(w http.ResponseWriter, _ *http.Request) {
		record("denied")
		w.WriteHeader(http.StatusForbidden)
	})
	mux.HandleFunc("POST /api/race", func(w http.ResponseWriter, req *http.Request) {
		_ = req.ParseForm()
		time.Sleep(30 * time.Millisecond)
		record("race:" + req.PostFormValue("id"))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-UI-Action", "1")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":403,"message":"竞态拒绝"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!!document.getElementById('inline-1')`, 3*time.Second); err != nil {
		t.Fatal(err)
	}

	// X08: 无权表单未输出
	if n, err := browser.Eval[int](s, `document.querySelectorAll('#denied-1').length`); err != nil || n != 0 {
		t.Fatalf("X08 无权表单不应出现在 DOM: %d %v", n, err)
	}

	// X02: 外置隐藏 403 -> 422，错误只进可见宿主 #blocks-status，CSRF 正确
	if err := s.Click("#btn-blk-1", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('blocks-status').textContent.includes('块1无权限')`, 3*time.Second); err != nil {
		t.Fatal("X02 403 未写入可见宿主:", err)
	}
	if err := s.Click("#btn-blk-2", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('blocks-status').textContent.includes('块2被引用')`, 3*time.Second); err != nil {
		t.Fatal("X02 422 未写入可见宿主:", err)
	}
	if got := countPrefix("blk:b1:tok-a0"); got != 1 {
		t.Fatalf("X02 b1 CSRF/请求次数异常: %d", got)
	}

	// X03: 无宿主两表交替失败，回退 toast，不写隐藏表单内部
	if err := s.Click("#btn-nh-a", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.body.textContent.includes('拒绝a1')`, 3*time.Second); err != nil {
		t.Fatal("X03 表A无宿主未显示 toast:", err)
	}
	if err := s.Click("#btn-nh-b", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.body.textContent.includes('拒绝b1')`, 3*time.Second); err != nil {
		t.Fatal("X03 表B无宿主未显示 toast:", err)
	}

	// X04: 共享宿主失败进 #seg-res，成功更新 #seg-res（未被内部节点抢占）
	if err := s.Click("#btn-seg-1", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('seg-res').textContent.includes('分群1禁止删除')`, 3*time.Second); err != nil {
		t.Fatal("X04 共享宿主失败未进 #seg-res:", err)
	}
	if err := s.Click("#btn-seg-2", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('seg-res').textContent.includes('分群2已删除')`, 3*time.Second); err != nil {
		t.Fatal("X04 共享宿主成功未更新 #seg-res:", err)
	}

	// X05: 双候选宿主不猜测，回退 toast；缺失外部目标阻止误发且报进 #missing-status
	if err := s.Click("#btn-ambig", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.body.textContent.includes('双宿主拒绝')`, 3*time.Second); err != nil {
		t.Fatal("X05 双候选未回退 toast:", err)
	}
	if cand, _ := browser.Eval[string](s, `(document.querySelector('.cand-1').textContent + document.querySelector('.cand-2').textContent).trim()`); cand != "" {
		t.Fatalf("X05 双候选宿主不应任选其一写入: %q", cand)
	}
	if err := s.Click("#btn-missing", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.getElementById('missing-status').textContent.includes('表单配置无效')`, 3*time.Second); err != nil {
		t.Fatal("X05 失效目标未报进可见宿主:", err)
	}
	if got := countPrefix("missing"); got != 0 {
		t.Fatalf("X05 失效目标不应发请求，实际 %d", got)
	}

	// X06: 危险确认：取消零请求；无 submitter requestSubmit 同样触发危险确认且确认只提交一次
	if err := s.Click("#btn-danger", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('.wb-confirm')?.open === true && document.querySelector('.wb-confirm-ok').classList.contains('btn-danger')`, 3*time.Second); err != nil {
		t.Fatal("X06 未弹出危险确认框:", err)
	}
	if _, err := browser.Eval[bool](s, `document.querySelector('.wb-confirm').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('.wb-confirm')?.open === false`, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := countPrefix("reason:"); got != 0 {
		t.Fatalf("X06 取消确认必须零请求，实际 %d", got)
	}
	if _, err := browser.Eval[bool](s, `document.getElementById('reason-del-1').requestSubmit(); true`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('.wb-confirm')?.open === true`, 3*time.Second); err != nil {
		t.Fatal("X06 无 submitter requestSubmit 未触发危险确认:", err)
	}
	if err := s.Click(".wb-confirm-ok", 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`!document.querySelector('.wb-confirm').open && [...document.querySelectorAll('#danger-status,.wb-toast')].some(el => el.checkVisibility() && el.textContent.includes('已删除原因'))`, 3*time.Second); err != nil {
		if countPrefix("reason:") == 0 {
			t.Fatal("X06 点击确认后未收到 POST:", err)
		}
		t.Fatal("X06 已收到 POST，未显示成功回执:", err)
	}
	if got := countPrefix("reason:r1:tok-a0"); got != 1 {
		t.Fatalf("X06 确认应仅提交一次且带 CSRF，实际 %d", got)
	}

	// X09: 连续 10 轮双击竞态，每轮仅提交一次
	for i := 1; i <= 10; i++ {
		before := countPrefix("race:")
		if _, err := browser.Eval[bool](s, `(() => { const st = document.getElementById('race-status'); st.textContent = ''; const b = document.getElementById('btn-race'); b.click(); b.click(); return true; })()`); err != nil {
			t.Fatal(err)
		}
		if err := s.WaitFor(`!document.getElementById('btn-race').disabled && document.getElementById('race-status').textContent.includes('竞态拒绝')`, 3*time.Second); err != nil {
			t.Fatalf("X09 第 %d 轮未正常结束: %v", i, err)
		}
		if got := countPrefix("race:") - before; got != 1 {
			t.Fatalf("X09 第 %d 轮双击产生 %d 次提交（期望 1）", i, got)
		}
	}
}
