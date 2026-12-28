//go:build uitest

package templates

import (
	"fmt"
	"go_wp/pkg/test/browser"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func reviewBlocksData() map[string]any {
	now := utils.NewJSONTime(time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local))
	headers := []map[string]any{
		{"ID": "h1", "ProjectID": "p1", "Name": "站点页眉A", "Kind": "header", "ReuseMode": "global", "UpdatedAt": now, "RefCount": int64(1)},
		{"ID": "h2", "ProjectID": "p1", "Name": "站点页眉B", "Kind": "header", "ReuseMode": "global", "UpdatedAt": now, "RefCount": int64(0)},
	}
	footers := []map[string]any{
		{"ID": "f1", "ProjectID": "p1", "Name": "站点页脚A", "Kind": "footer", "ReuseMode": "global", "UpdatedAt": now, "RefCount": int64(1)},
	}
	blocks := make([]map[string]any, 0, 20)
	for i := 1; i <= 20; i++ {
		blocks = append(blocks, map[string]any{
			"ID": fmt.Sprintf("b%d", i), "ProjectID": "p1",
			"Name": fmt.Sprintf("内容块%02d", i), "Kind": "block",
			"ReuseMode": "template", "UpdatedAt": now, "RefCount": int64(0),
		})
	}
	return map[string]any{
		"lang":            "zh-CN",
		"title":           "全局块",
		"menu":            "pages",
		"csrf_token":      "tok-review",
		"SelectedProject": "p1",
		"Projects":        []map[string]any{{"ID": "p1", "Name": "官网"}},
		"Headers":         headers,
		"Footers":         footers,
		"Blocks":          blocks,
		"canAccess": func(path string, methods ...string) bool {
			return path == "/api/block/delete" || path == "/api/block/bulk-delete" || path == "/api/block/list"
		},
		"resource": func(path, method string) *pageview.Resource {
			if path == "/api/block/delete" || path == "/api/block/bulk-delete" {
				return &pageview.Resource{URL: path, Title: "区块"}
			}
			return nil
		},
	}
}

func reviewBotsData(n int) map[string]any {
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)
	bots := make([]map[string]any, 0, n)
	bindings := make([]map[string]any, 0, n)
	for i := 1; i <= n; i++ {
		bots = append(bots, map[string]any{
			"ID": fmt.Sprintf("bot%d", i), "Name": fmt.Sprintf("机器人%02d", i),
			"Platform": "feishu", "AppID": fmt.Sprintf("cli_%d", i),
			"ConnState": "connected", "ConnError": "", "Status": 1, "Remark": "",
			"CanTest": true, "CanInspect": true, "CanBindDirect": true, "NextStatus": 0,
			"UpdatedAt": now,
		})
		bindings = append(bindings, map[string]any{
			"ID": fmt.Sprintf("bd%d", i), "AdminName": fmt.Sprintf("管理员%02d", i),
			"AdminUserID": uint64(1), "CanUnbind": true, "BotName": fmt.Sprintf("机器人%02d", i),
			"BotPlatform": "feishu", "ExternalUserID": fmt.Sprintf("ou_%d", i),
			"ExternalName": "张三", "CreatedAt": now,
		})
	}
	return map[string]any{
		"title": "IM 机器人",
		"menu":  "imbot",

		"Bots":     bots,
		"Bindings": bindings,
	}
}

func TestReviewHiddenFormErrorHostBrowser(t *testing.T) {
	allowAll := func(string, ...string) bool { return true }
	resAll := func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} }

	blocksPage := renderAdminPage(t, "block/blocks.html", reviewBlocksData())
	botsPage := renderWithRoutes(t, "/admin/imbot/bots", "admin/imbot/bots.html", map[string]string{
		"admin.imbot.bots":       "/admin/imbot/bots",
		"admin.imbot.botNew":     "/admin/imbot/bots/new",
		"admin.imbot.botEdit":    "/admin/imbot/bots/edit",
		"admin.imbot.botTest":    "/admin/imbot/bots/test",
		"admin.imbot.botCaps":    "/admin/imbot/bots/capabilities",
		"admin.imbot.bindPicker": "/admin/imbot/bindings/picker",
	}, reviewBotsData(10), allowAll, resAll)

	t.Run("blocks_long_list_403_422_network_retry", func(t *testing.T) {
		var mu sync.Mutex
		var calls []string
		var hits atomic.Int32
		var mode atomic.Value
		mode.Store("403")

		mux := http.NewServeMux()
		mountStaticAssets(mux)
		mux.HandleFunc("GET /blocks", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(blocksPage))
		})
		mux.HandleFunc("POST /api/block/delete", func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			cur, _ := mode.Load().(string)
			mu.Lock()
			calls = append(calls, cur+":"+r.PostForm.Get("id"))
			mu.Unlock()
			hits.Add(1)
			if cur == "net" {
				if hj, ok := w.(http.Hijacker); ok {
					conn, _, err := hj.Hijack()
					if err == nil {
						_ = conn.Close()
						return
					}
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			switch cur {
			case "403":
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`<div role="alert" data-ui-error>无权删除区块</div>`))
			case "422":
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`<div role="alert" data-ui-error>区块仍被页面引用</div>`))
			default:
				_, _ = w.Write([]byte(`<p role="status">已删除</p>`))
			}
		})
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		s := openRound2Browser(t, srv.URL)
		if err := s.Navigate(srv.URL + "/blocks"); err != nil {
			t.Fatal(err)
		}

		// 检查唯一 ID、hidden-form、按钮归属与长列表数量
		metaOK, err := browser.Eval[string](s, `(() => {
			const forms = Array.from(document.querySelectorAll('form[id^="block-del-"]'));
			if (forms.length !== 23) return 'forms=' + forms.length;
			const ids = new Set();
			for (const f of forms) {
				const fid = f.getAttribute('id');
				if (ids.has(fid)) return 'dup=' + fid;
				ids.add(fid);
				if (!f.classList.contains('hidden-form')) return 'missing-hidden=' + fid;
				if (!document.querySelector('button[form="' + fid + '"]')) return 'missing-btn=' + fid;
			}
			return '';
		})()`)
		if err != nil || metaOK != "" {
			t.Fatalf("blocks 表单元数据检查失败: %q %v", metaOK, err)
		}

		submitRow := func(id string) {
			t.Helper()
			if _, err := browser.Eval[string](s, fmt.Sprintf(`(() => {
				const b = document.querySelector('button[form="block-del-%s"]');
				b.scrollIntoView({block:'center'});
				b.focus();
				b.click();
				return '';
			})()`, id)); err != nil {
				t.Fatal(err)
			}
			if err := s.WaitFor(`(() => { const d = document.querySelector('dialog.wb-confirm'); return !!d && d.open; })()`, 5*time.Second); err != nil {
				t.Fatalf("确认框未打开 (%s): %v", id, err)
			}
			if _, err := browser.Eval[string](s, `document.querySelector('dialog.wb-confirm .wb-confirm-ok').click(); ''`); err != nil {
				t.Fatal(err)
			}
		}

		// 1) 首行 403 → 写入外置宿主错误区，不进隐藏表单，不弹重复 toast
		submitRow("h1")
		waitHits(t, &hits, 1)
		if err := s.WaitFor(`(() => {
			const f = document.getElementById('block-del-h1');
			const host = f.closest('[data-write-host]');
			const boxes = Array.from(host.querySelectorAll('[data-write-status]')).filter(el => !el.closest('form'));
			const nonEmpty = Array.from(document.querySelectorAll('[data-write-status]')).filter(el => el.textContent.trim() !== '');
			const toasts = document.querySelectorAll('.wb-toast');
			return boxes.length === 1 && !boxes[0].hidden && boxes[0].textContent.includes('无权删除区块') && nonEmpty.length === 1 && toasts.length === 0 && !document.activeElement?.closest('.hidden-form');
		})()`, 5*time.Second); err != nil {
			t.Fatalf("403 宿主错误区路由异常: %v", err)
		}

		// 2) 长列表末段 b19 422 → 覆盖原宿主错误区，仍然只有 1 条错误且不落表尾表单
		mode.Store("422")
		submitRow("b19")
		waitHits(t, &hits, 2)
		if err := s.WaitFor(`(() => {
			const f = document.getElementById('block-del-b19');
			const host = f.closest('[data-write-host]');
			const box = Array.from(host.querySelectorAll('[data-write-status]')).find(el => !el.closest('form'));
			const nonEmpty = Array.from(document.querySelectorAll('[data-write-status]')).filter(el => el.textContent.trim() !== '');
			const toasts = document.querySelectorAll('.wb-toast');
			return box && box.textContent.includes('区块仍被页面引用') && !box.textContent.includes('无权删除区块') && nonEmpty.length === 1 && toasts.length === 0 && !document.activeElement?.closest('.hidden-form');
		})()`, 5*time.Second); err != nil {
			t.Fatalf("422 宿主错误区路由异常: %v", err)
		}

		// 3) 网络中断 → 宿主错误区显示失败，隐藏表单内仍为空
		mode.Store("net")
		submitRow("b20")
		if err := s.WaitFor(`(() => {
			const f = document.getElementById('block-del-b20');
			const inner = f.querySelector('[data-write-status]');
			const host = f.closest('[data-write-host]');
			const box = Array.from(host.querySelectorAll('[data-write-status]')).find(el => !el.closest('form'));
			const button = document.querySelector('button[form="block-del-b20"]');
			return !!button && !button.disabled && !f.hasAttribute('aria-busy') &&
				(!inner || inner.textContent.trim() === '') && !!box && !box.hidden && box.textContent.trim() !== '' &&
				!box.textContent.includes('区块仍被页面引用') && !document.activeElement?.closest('.hidden-form');
		})()`, 5*time.Second); err != nil {
			t.Fatalf("网络失败后宿主错误区异常: %v", err)
		}
		mu.Lock()
		netCount := hits.Load()
		t.Logf("网络中断后请求序列 (%d): %v", netCount, calls)
		mu.Unlock()
		if netCount < 3 {
			t.Fatalf("网络中断请求未到达服务端: %d", netCount)
		}

		// 4) 重试 200 → 恰好再发 1 次请求并触发重载
		mode.Store("200")
		submitRow("b20")
		waitHits(t, &hits, netCount+1)
		time.Sleep(300 * time.Millisecond)

		mu.Lock()
		gotCalls := append([]string(nil), calls...)
		mu.Unlock()
		if gotCalls[0] != "403:h1" || gotCalls[1] != "422:b19" || gotCalls[len(gotCalls)-1] != "200:b20" {
			t.Fatalf("blocks 请求序列异常: %v", gotCalls)
		}
		for _, c := range gotCalls[2 : len(gotCalls)-1] {
			if c != "net:b20" {
				t.Fatalf("网络失败阶段出现非预期请求: %v", gotCalls)
			}
		}
		for _, iss := range s.Issues() {
			if iss.Kind == "exception" {
				t.Errorf("浏览器 JS 异常: %s", iss.Detail)
			}
			if iss.Kind == "console-error" && !strings.Contains(iss.Detail, "ERR_EMPTY_RESPONSE") && !strings.Contains(iss.Detail, "Failed to load resource") && !strings.Contains(iss.Detail, "Failed to fetch") {
				t.Errorf("浏览器非预期 console-error: %s", iss.Detail)
			}
		}
	})

	t.Run("imbot_two_tables_toast_routing_no_duplicate_nodes", func(t *testing.T) {
		var mu sync.Mutex
		var botFormData, bindFormData string
		var hits atomic.Int32

		mux := http.NewServeMux()
		mountStaticAssets(mux)
		mux.HandleFunc("GET /bots", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(botsPage))
		})
		mux.HandleFunc("POST /api/imbot/bot/delete", func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			mu.Lock()
			botFormData = r.PostForm.Encode()
			mu.Unlock()
			hits.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<div role="alert" data-ui-error>无权删除机器人</div>`))
		})
		mux.HandleFunc("POST /api/imbot/binding/delete", func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			mu.Lock()
			bindFormData = r.PostForm.Encode()
			mu.Unlock()
			hits.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`<div role="alert" data-ui-error>解绑参数无效</div>`))
		})
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		s := openRound2Browser(t, srv.URL)
		if err := s.Navigate(srv.URL + "/bots"); err != nil {
			t.Fatal(err)
		}

		// 检查两张表的 30 个隐藏表单：唯一 ID、CSRF 和单一结果区，隐藏表单不生成不可见的状态区
		metaOK, err := browser.Eval[string](s, `(() => {
			const forms = Array.from(document.querySelectorAll('form.hidden-form'));
			if (forms.length !== 30) return 'forms=' + forms.length;
			const ids = new Set();
			for (const f of forms) {
				const formID = f.getAttribute("id");
				if (!formID || ids.has(formID)) return 'bad-id=' + formID;
				ids.add(formID);
				if (f.querySelectorAll('[data-write-result]').length !== 1) return 'res-count=' + formID;
				if (f.querySelectorAll('[data-write-status]').length !== 0) return 'st-count=' + formID;
				if (!f.querySelector('input[name="csrf_token"]')) return 'no-csrf=' + formID;
			}
			return '';
		})()`)
		if err != nil || metaOK != "" {
			t.Fatalf("imbot 隐藏表单检查失败: %q %v", metaOK, err)
		}

		// 第一张表 bot-del-bot1 403 → toast 显示，隐藏表单内部为空
		if _, err := browser.Eval[string](s, `document.querySelector('button[form="bot-del-bot1"]').click(); ''`); err != nil {
			t.Fatal(err)
		}
		waitHits(t, &hits, 1)
		if err := s.WaitFor(`(() => {
			const toasts = Array.from(document.querySelectorAll('.wb-toast.is-error')).filter(t => t.textContent.includes('无权删除机器人'));
			const nonEmptyHidden = Array.from(document.querySelectorAll('form.hidden-form [data-write-status],form.hidden-form [data-write-result]')).filter(el => el.textContent.trim() !== '');
			return toasts.length === 1 && nonEmptyHidden.length === 0;
		})()`, 5*time.Second); err != nil {
			t.Fatalf("bot-del 403 未落入唯一 toast（或落入隐藏表单）: %v", err)
		}

		// 第二张表 bind-del-bd10 422 → toast 显示，隐藏表单内部仍为空
		if _, err := browser.Eval[string](s, `(() => { const b = document.querySelector('button[form="bind-del-bd10"]'); b.scrollIntoView({block:'center'}); b.click(); return ''; })()`); err != nil {
			t.Fatal(err)
		}
		waitHits(t, &hits, 2)
		if err := s.WaitFor(`(() => {
			const toasts = Array.from(document.querySelectorAll('.wb-toast.is-error')).filter(t => t.textContent.includes('解绑参数无效'));
			const nonEmptyHidden = Array.from(document.querySelectorAll('form.hidden-form [data-write-status],form.hidden-form [data-write-result]')).filter(el => el.textContent.trim() !== '');
			return toasts.length === 1 && nonEmptyHidden.length === 0;
		})()`, 5*time.Second); err != nil {
			t.Fatalf("bind-del 422 未落入唯一 toast（或落入隐藏表单）: %v", err)
		}

		mu.Lock()
		gotBot, gotBind := botFormData, bindFormData
		mu.Unlock()
		if !strings.Contains(gotBot, "id=bot1") || !strings.Contains(gotBot, "csrf_token=tok-review") {
			t.Fatalf("bot-del FormData 异常: %s", gotBot)
		}
		if !strings.Contains(gotBind, "id=bd10") || !strings.Contains(gotBind, "csrf_token=tok-review") {
			t.Fatalf("bind-del FormData 异常: %s", gotBind)
		}
		assertNoRuntimeIssues(t, s)
	})
}

func TestReviewReasonDeleteDangerConfirmBrowser(t *testing.T) {
	routes := map[string]string{
		"admin.inventory.reasons":          "/admin/inventory/reasons",
		"admin.inventory.reasonsNew":       "/admin/inventory/reasons/new",
		"admin.inventory.reasonsEdit":      "/admin/inventory/reasons/edit",
		"admin.inventory.warehouses":       "/admin/inventory/warehouses",
		"admin.inventory.settings":         "/admin/inventory/settings",
		"admin.purchase.sources":           "/admin/inventory/sources",
		"admin.purchase.purchasesSettings": "/admin/inventory/purchases/settings",
	}
	baseData := map[string]any{
		"title":           "变动原因字典",
		"menu":            "inventory",
		"SelectedProject": "pr1",
		"ListQuery":       "project=pr1&keyword=vip",
		"Projects":        []map[string]any{{"ID": "pr1", "Name": "官网"}},
		"Reasons": []map[string]any{
			{"ID": "r0", "Code": "purchase_in", "Name": "采购入库", "Direction": "in", "IsBuiltin": true, "CanEdit": false, "NextStatus": "", "Status": "active", "Sort": 0},
			{"ID": "r1", "Code": "vip_gift", "Name": "会员赠品", "Direction": "out", "IsBuiltin": false, "CanEdit": true, "NextStatus": "disabled", "Status": "active", "Sort": 1},
		},
	}
	allowAll := func(string, ...string) bool { return true }
	noDel := func(p string, _ ...string) bool { return p != "/admin/inventory/reason/delete" }
	resAll := func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} }

	page := renderWithRoutes(t, "/admin/inventory/reasons", "admin/inventory/inventory_reasons.html", routes, baseData, allowAll, resAll)
	roPage := renderWithRoutes(t, "/admin/inventory/reasons", "admin/inventory/inventory_reasons.html", routes, baseData, noDel, resAll)

	var hits atomic.Int32
	var gotQuery, gotBody atomic.Value
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /reasons", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("GET /reasons-nodel", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(roPage))
	})
	mux.HandleFunc("POST /admin/inventory/reason/delete", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotQuery.Store(r.URL.RawQuery)
		gotBody.Store(r.PostForm.Encode())
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<p role="status">已删除</p>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/reasons"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`(() => { const b = document.querySelector('button[form="reason-del-r1"]'); return !!b && !b.hidden; })()`, 5*time.Second); err != nil {
		t.Fatalf("删除按钮未显示: %v", err)
	}

	// 内置原因 r0 不得输出删除按钮或表单；r1 唯一关联且带 hidden-form 与 data-confirm-danger
	domCheck, err := browser.Eval[string](s, `(() => {
		if (document.querySelector('button[form="reason-del-r0"], #reason-del-r0')) return 'builtin-has-del';
		const f = document.getElementById('reason-del-r1');
		const b = document.querySelector('button[form="reason-del-r1"]');
		if (!f || !b || b.form !== f) return 'bad-link';
		if (!f.classList.contains('hidden-form')) return 'missing-hidden';
		if (!f.hasAttribute('data-confirm-danger')) return 'missing-danger';
		if (!f.querySelector('input[name="csrf_token"]')) return 'missing-csrf';
		return '';
	})()`)
	if err != nil || domCheck != "" {
		t.Fatalf("inventory_reasons DOM 检查失败: %q %v", domCheck, err)
	}

	// 点击删除 → 确认框危险按钮含 btn-danger → 取消零请求且焦点回到触发按钮
	if _, err := browser.Eval[string](s, `(() => { const b = document.querySelector('button[form="reason-del-r1"]'); b.focus(); b.click(); return ''; })()`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`(() => {
		const d = document.querySelector('dialog.wb-confirm');
		const ok = d && d.querySelector('.wb-confirm-ok');
		const msg = d && d.querySelector('.wb-confirm-msg');
		return !!d && d.open && !!ok && ok.classList.contains('btn-danger') && !!msg && msg.textContent.includes('删除该变动原因');
	})()`, 5*time.Second); err != nil {
		t.Fatalf("危险确认框未显示 btn-danger 或原取词文案: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('dialog.wb-confirm .wb-confirm-cancel').click(); ''`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("取消危险确认后仍发起了 %d 次 POST", hits.Load())
	}
	focusedBack, err := browser.Eval[bool](s, `document.activeElement === document.querySelector('button[form="reason-del-r1"]')`)
	if err != nil || !focusedBack {
		t.Fatalf("取消确认后焦点未回到删除按钮: %v %v", focusedBack, err)
	}

	// 再次确认 → 恰好 1 次 POST，保留查询参数与完整 FormData
	if _, err := browser.Eval[string](s, `document.querySelector('button[form="reason-del-r1"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`(() => { const d = document.querySelector('dialog.wb-confirm'); return !!d && d.open; })()`, 5*time.Second); err != nil {
		t.Fatalf("确认框未再次打开: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('dialog.wb-confirm .wb-confirm-ok').click(); ''`); err != nil {
		t.Fatal(err)
	}
	waitHits(t, &hits, 1)
	time.Sleep(200 * time.Millisecond)
	if hits.Load() != 1 {
		t.Fatalf("确认后重复提交: hits=%d", hits.Load())
	}
	if q, _ := gotQuery.Load().(string); q != "project=pr1&keyword=vip" {
		t.Fatalf("查询参数丢失: %q", q)
	}
	if body, _ := gotBody.Load().(string); !strings.Contains(body, "projectId=pr1") || !strings.Contains(body, "id=r1") || !strings.Contains(body, "csrf_token=tok-review") {
		t.Fatalf("FormData 不完整: %s", body)
	}

	// 无删除权限时不输出删除按钮或删除表单
	if err := s.Navigate(srv.URL + "/reasons-nodel"); err != nil {
		t.Fatal(err)
	}
	noDelOK, err := browser.Eval[bool](s, `!document.querySelector('button[form^="reason-del-"], form[id^="reason-del-"]')`)
	if err != nil || !noDelOK {
		t.Fatalf("无删除权限仍输出删除控件: %v %v", noDelOK, err)
	}
	assertNoRuntimeIssues(t, s)
}

func TestReviewMailSegmentsBrowser(t *testing.T) {
	routes := map[string]string{
		"admin.mail.segments":     "/admin/mail/segments",
		"admin.mail.segmentsNew":  "/admin/mail/segments/new",
		"admin.mail.segmentsForm": "/admin/mail/segments/form",
	}
	data := map[string]any{
		"title": "联系人分群",
		"menu":  "mail",
		"Items": []map[string]any{{"ID": "s1", "Name": "VIP客户", "MemberCount": 12}},
	}
	allowAll := func(string, ...string) bool { return true }
	denyAll := func(string, ...string) bool { return false }
	resAll := func(u, m string) *pageview.Resource { return &pageview.Resource{URL: u, Title: u} }

	page := renderWithRoutes(t, "/admin/mail/segments", "admin/mail/mail_segments.html", routes, data, allowAll, resAll)
	roPage := renderWithRoutes(t, "/admin/mail/segments", "admin/mail/mail_segments.html", routes, data, denyAll, func(string, string) *pageview.Resource { return nil })

	var newLoads, editLoads, delHits atomic.Int32
	var editQuery atomic.Value
	mux := http.NewServeMux()
	mountStaticAssets(mux)
	mux.HandleFunc("GET /segments", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("GET /segments-ro", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(roPage))
	})
	mux.HandleFunc("GET /admin/mail/segments/new", func(w http.ResponseWriter, r *http.Request) {
		newLoads.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<form data-drawer-fragment method="post" action="/admin/mail/segment/save"><p>新建分群抽屉片段</p><button type="button" data-drawer-close>关闭</button></form>`))
	})
	mux.HandleFunc("GET /admin/mail/segments/form", func(w http.ResponseWriter, r *http.Request) {
		editQuery.Store(r.URL.RawQuery)
		editLoads.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<form data-drawer-fragment method="post" action="/admin/mail/segment/save"><p>编辑分群抽屉片段</p><button type="button" data-drawer-close>关闭</button></form>`))
	})
	mux.HandleFunc("POST /admin/mail/segment/delete", func(w http.ResponseWriter, r *http.Request) {
		delHits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<div role="alert" data-ui-error>无权删除分群</div>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	s := openRound2Browser(t, srv.URL)
	if err := s.Navigate(srv.URL + "/segments"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`(() => { const b = document.querySelector('button[form="seg-del-s1"]'); return !!b && !b.hidden; })()`, 5*time.Second); err != nil {
		t.Fatalf("删除按钮未显示: %v", err)
	}

	// 无嵌套表单，seg-del-s1 内无隐藏 result/status
	structCheck, err := browser.Eval[string](s, `(() => {
		if (document.querySelector('form form')) return 'nested-form';
		const f = document.getElementById('seg-del-s1');
		if (!f) return 'missing-seg-del';
		if (f.querySelector('[data-write-result], [data-write-status]')) return 'inner-hijack';
		return '';
	})()`)
	if err != nil || structCheck != "" {
		t.Fatalf("mail_segments 结构检查失败: %q %v", structCheck, err)
	}

	// 新建抽屉开/关
	if _, err := browser.Eval[string](s, `document.querySelector('[data-drawer-src="/admin/mail/segments/new"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer-body]').textContent.includes('新建分群抽屉片段')`, 5*time.Second); err != nil {
		t.Fatalf("新建抽屉未加载: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('[data-drawer-body] [data-drawer-close]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer]').hidden === true`, 5*time.Second); err != nil {
		t.Fatalf("新建抽屉未关闭: %v", err)
	}

	// 编辑抽屉开/关
	if _, err := browser.Eval[string](s, `document.querySelector('[data-drawer-src*="/admin/mail/segments/form"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer-body]').textContent.includes('编辑分群抽屉片段')`, 5*time.Second); err != nil {
		t.Fatalf("编辑抽屉未加载: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('[data-drawer-body] [data-drawer-close]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`document.querySelector('[data-drawer]').hidden === true`, 5*time.Second); err != nil {
		t.Fatalf("编辑抽屉未关闭: %v", err)
	}
	if newLoads.Load() != 1 || editLoads.Load() != 1 {
		t.Fatalf("抽屉加载次数异常 new=%d edit=%d", newLoads.Load(), editLoads.Load())
	}
	if q, _ := editQuery.Load().(string); q != "id=s1" {
		t.Fatalf("编辑抽屉 URL 参数异常: %q", q)
	}

	// 403 删除错误应写入外置 #seg-write-result，不进 #seg-del-s1
	if _, err := browser.Eval[string](s, `document.querySelector('button[form="seg-del-s1"]').click(); ''`); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(`(() => { const d = document.querySelector('dialog.wb-confirm'); return !!d && d.open; })()`, 5*time.Second); err != nil {
		t.Fatalf("确认框未打开: %v", err)
	}
	if _, err := browser.Eval[string](s, `document.querySelector('dialog.wb-confirm .wb-confirm-ok').click(); ''`); err != nil {
		t.Fatal(err)
	}
	waitHits(t, &delHits, 1)
	if err := s.WaitFor(`(() => {
		const outer = document.getElementById('seg-write-result');
		return !!outer && !outer.hidden && outer.textContent.includes('无权删除分群');
	})()`, 5*time.Second); err != nil {
		t.Fatalf("403 错误未落入外置 #seg-write-result: %v", err)
	}

	// 只读无抽屉入口、无删除按钮、无表单
	if err := s.Navigate(srv.URL + "/segments-ro"); err != nil {
		t.Fatal(err)
	}
	roOK, err := browser.Eval[bool](s, `!document.querySelector('.stack [data-drawer-src], .stack button[form^="seg-del-"], .stack form')`)
	if err != nil || !roOK {
		t.Fatalf("只读状态下仍输出操作入口: %v %v", roOK, err)
	}
	assertNoRuntimeIssues(t, s)
}
