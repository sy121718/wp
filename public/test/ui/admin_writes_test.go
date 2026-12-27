//go:build uitest

package ui_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/routers"
	"go_wp/pkg/casbin"
	"go_wp/pkg/database"
	"go_wp/pkg/test/browser"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

const uiWait = 8 * time.Second

// adminBrowser 为写入和视觉巡检分别创建独立应用、测试库及浏览器会话。
func adminBrowser(t *testing.T) (*browser.Session, *gorm.DB, string, *atomic.Int32) {
	t.Helper()
	if os.Getenv("TEST_REDIS_ADDR") == "" {
		t.Fatal("请用 TEST_REDIS_ADDR 指定本次浏览器写测专用的 Redis 端点")
	}
	t.Setenv("GOWP_ENV", "test")
	t.Setenv("GOWP_SERVER_MODE", "debug")
	t.Setenv("GOWP_ENABLE_DEV_LOGIN", "1")
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	cfg := support.NewComponentTestConfig(t)
	viewRoot, err := filepath.Abs("../../../internal/templates")
	checkUI(t, err)
	runDir := t.TempDir()
	checkUI(t, os.Mkdir(filepath.Join(runDir, "internal"), 0o700))
	checkUI(t, os.Symlink(viewRoot, filepath.Join(runDir, "internal", "templates")))
	t.Chdir(runDir)
	var assembly *routers.Assembly
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath: cfg, InitComponents: true,
		RouteRegistrar: func(r *web.Router) {
			var buildErr error
			assembly, buildErr = routers.BuildAssembly(t.Context(), r, nil)
			if buildErr != nil {
				assembly.Stop()
				t.Fatal(buildErr)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		assembly.Stop()
		if err := cleanup(); err != nil {
			t.Error(err)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	// 示例路由只在开发模式注册，给隔离库的测试角色单独授权。
	for _, path := range []string{"/admin/dev/ui-kit", "/admin/dev/ui-kit/stream"} {
		checkUI(t, db.Exec(`INSERT INTO sys_casbin_rule(ptype, v0, v1, v2, v3) VALUES ('p', '1', ?, 'GET', 'system:diagnostics')`, path).Error)
	}
	checkUI(t, casbin.ReloadPolicy())
	project := uuid.NewString()
	support.SeedProjectRow(t, db, project, "后台批量验收")
	// 在真实服务器入口计数，避免页面只显示一次成功却重复发出写请求。
	var writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/admin/inventory/") {
			writes.Add(1)
		}
		engine.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 7*time.Minute)
	t.Cleanup(cancel)
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	t.Cleanup(func() { printIssues(s.Issues()) })
	if err := loginAdmin(s, "/admin/inventory/reasons?project="+project); err != nil {
		t.Fatal(err)
	}
	return s, db, project, &writes
}

// TestAdminWrites 驱动隔离应用的真实写入口，并读回持久状态。
func TestAdminWrites(t *testing.T) {
	s, db, project, writes := adminBrowser(t)
	checkCost := func(t *testing.T, before int32) {
		t.Helper()
		if delta := writes.Load() - before; delta != 1 {
			t.Fatalf("一次批量提交应只有一次库存写请求，实际 %d", delta)
		}
	}

	t.Run("主题切换后主标题和操作按钮可读", func(t *testing.T) {
		defer s.CaptureFailure(t)
		checkUI(t, s.Navigate(s.BaseURL()+"/admin/dev/ui-kit"))
		const theme = `document.documentElement.dataset.theme`
		initial, err := browser.Eval[string](s, theme)
		checkUI(t, err)
		if initial != "dark" && initial != "light" {
			t.Fatalf("未知初始主题 %q", initial)
		}
		var previous string
		for i := range 2 {
			checkUI(t, s.WaitFor(`document.fonts.status==='loaded' && !document.getAnimations().some(a=>a.playState==='running' && a.effect.getTiming().iterations!==Infinity)`, uiWait))
			s.CheckVisual(t, "h1.topbar-title", "title", false)
			s.CheckVisual(t, `button[data-modal-open="uikit-modal"]`, "label", true)
			color, err := browser.Eval[string](s, `getComputedStyle(document.querySelector('h1.topbar-title')).color`)
			checkUI(t, err)
			if i == 1 && color == previous {
				t.Fatalf("切换主题后标题颜色未变化：%s", color)
			}
			previous = color
			checkUI(t, s.Click(`[data-theme-toggle]`, uiWait))
			want := initial
			if i == 0 {
				want = map[string]string{"light": "dark", "dark": "light"}[initial]
			}
			checkUI(t, s.WaitFor(theme+`===`+jsString(want), uiWait))
		}
	})

	t.Run("弹窗组件打开和关闭", func(t *testing.T) {
		defer s.CaptureFailure(t)
		checkUI(t, s.Navigate(s.BaseURL()+"/admin/dev/ui-kit"))
		checkUI(t, s.Click(`button[data-modal-open="uikit-modal"]`, uiWait))
		checkUI(t, s.WaitFor(overlayReady("弹窗"), uiWait))
		checkUI(t, closeOverlay(s, "弹窗"))
	})

	t.Run("库存原因批量停用", func(t *testing.T) {
		defer s.CaptureFailure(t)
		start := writes.Load()
		var first, second int64
		insert := `INSERT INTO inventory_change_reasons(project_id, code, name, direction) VALUES (?, ?, ?, 'adjust') RETURNING id`
		checkUI(t, db.Raw(insert, project, "ui_reason_a", "验收原因甲").Scan(&first).Error)
		checkUI(t, db.Raw(insert, project, "ui_reason_b", "验收原因乙").Scan(&second).Error)
		path := s.BaseURL() + "/admin/inventory/reasons?project=" + project
		checkUI(t, s.Navigate(path))
		checkUI(t, s.Click(rowCheck(fmt.Sprint(first)), uiWait))
		checkUI(t, s.Click(rowCheck(fmt.Sprint(second)), uiWait))
		checkUI(t, s.WaitFor(`document.querySelectorAll('#reasons-bulk-form [data-check-item]:checked').length === 2`, uiWait))
		before, err := s.DocID()
		checkUI(t, err)
		checkUI(t, s.Click(`#reasons-bulk-form [data-bulk-bar]:not([hidden]) button[value="disabled"]`, uiWait))
		checkUI(t, s.WaitNewDoc(before, uiWait))
		var count int64
		checkUI(t, db.Table("inventory_change_reasons").Where("project_id = ? AND id IN ? AND status = ?", project, []int64{first, second}, "disabled").Count(&count).Error)
		if count != 2 {
			t.Fatalf("刷新后应有两条停用记录，实际 %d", count)
		}
		checkCost(t, start)
	})

	t.Run("采购混合批次拒绝并保留有效单", func(t *testing.T) {
		defer s.CaptureFailure(t)
		start := writes.Load()
		first, second, frozen := seedUIPurchaseOrders(t, db, project)
		path := s.BaseURL() + "/admin/inventory/purchases?project=" + project
		checkUI(t, s.Navigate(path))
		checkUI(t, s.Click(rowCheck(first), uiWait))
		checkUI(t, s.Click(rowCheck(frozen), uiWait))
		const form = `form[method="post"][action="/admin/inventory/purchases/bulk-cancel"]`
		const submit = form + ` [data-bulk-bar]:not([hidden]) button[type="submit"]`
		confirmPurchase := func() {
			t.Helper()
			checkUI(t, s.Click(submit, uiWait))
			const dialog = `dialog.wb-confirm[open]`
			checkUI(t, s.WaitFor(`!!document.querySelector('`+dialog+` .wb-confirm-msg')`, uiWait))
			message, err := browser.Eval[string](s, `document.querySelector('`+dialog+` .wb-confirm-msg').textContent`)
			checkUI(t, err)
			if !strings.Contains(message, "取消") || !strings.Contains(message, "采购") {
				t.Fatalf("采购单批量取消确认提示不符：%q", message)
			}
			if writes.Load() != start {
				t.Fatal("确认前已经发出了库存写请求")
			}
			checkUI(t, s.Click(dialog+` .wb-confirm-ok`, uiWait))
		}
		before, err := s.DocID()
		checkUI(t, err)
		confirmPurchase()
		const failure = form + ` [data-write-status][role="alert"][data-tone="error"]:not([hidden])`
		checkUI(t, s.WaitFor(`(function(){const box=document.querySelector(`+jsString(failure)+`);return !!box && box.getClientRects().length>0 && !!box.querySelector('[data-error-summary] li');})()`, uiWait))
		details, err := browser.Eval[[]string](s, `Array.from(document.querySelectorAll(`+jsString(failure+` [data-error-summary] li`)+`),el=>el.textContent.trim())`)
		checkUI(t, err)
		if len(details) != 1 || !strings.Contains(details[0], "UI-PO-3") || !strings.Contains(details[0], "冻结") {
			t.Fatalf("采购拒绝必须显示被冻结单据及原因：%q", details)
		}
		conflicts := 0
		for _, issue := range s.Issues() {
			if issue.Kind == "HTTP 409" && strings.HasSuffix(issue.URL, "/admin/inventory/purchases/bulk-cancel") {
				conflicts++
			}
		}
		if conflicts != 1 {
			t.Fatalf("混合批次应只有一次真实409响应，实际%d", conflicts)
		}
		after, err := s.DocID()
		checkUI(t, err)
		if after != before {
			t.Fatal("失败后执行了成功刷新的动作")
		}
		var status string
		checkUI(t, db.Table("inventory_purchase_orders").Select("status").Where("id = ?", first).Scan(&status).Error)
		if status != "ordered" {
			t.Fatalf("混合批次写入了有效单：%s", status)
		}
		checkCost(t, start)
		start = writes.Load()
		checkUI(t, s.Click(rowCheck(frozen), uiWait))
		checkUI(t, s.Click(rowCheck(second), uiWait))
		confirmPurchase()
		checkUI(t, s.WaitNewDoc(before, uiWait))
		var count int64
		checkUI(t, db.Table("inventory_purchase_orders").Where("id IN ? AND status = ?", []string{first, second}, "cancelled").Count(&count).Error)
		if count != 2 {
			t.Fatalf("有效采购单没有整批取消：%d", count)
		}
		checkCost(t, start)
	})

	for _, issue := range s.Issues() {
		if issue.Kind == "HTTP 409" && strings.HasSuffix(issue.URL, "/admin/inventory/purchases/bulk-cancel") {
			continue
		}
		t.Errorf("非预期页面故障 %s %s：%s", issue.Kind, issue.URL, issue.Detail)
	}
}

func checkUI(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func rowCheck(value string) string {
	return `input[data-check-item][value=` + jsString(value) + `]`
}

func seedUIPurchaseOrders(t *testing.T, db *gorm.DB, project string) (string, string, string) {
	t.Helper()
	warehouse, source := uuid.NewString(), uuid.NewString()
	checkUI(t, db.Exec(`INSERT INTO inventory_warehouses(id, project_id, code, name) VALUES (?, ?, 'UI', '验收仓')`, warehouse, project).Error)
	checkUI(t, db.Exec(`INSERT INTO inventory_sources(id, project_id, code, name) VALUES (?, ?, 'UI', '验收货源')`, source, project).Error)
	first, second, frozen := uuid.NewString(), uuid.NewString(), uuid.NewString()
	now := time.Now().UTC()
	for _, row := range []struct {
		id, code, status string
		frozenAt         *time.Time
	}{
		{id: first, code: "UI-PO-1", status: "ordered"},
		{id: second, code: "UI-PO-2", status: "ordered"},
		{id: frozen, code: "UI-PO-3", status: "received", frozenAt: &now},
	} {
		checkUI(t, db.Exec(`INSERT INTO inventory_purchase_orders(id, project_id, source_id, warehouse_id, code, status, frozen_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, row.id, project, source, warehouse, row.code, row.status, row.frozenAt).Error)
	}
	return first, second, frozen
}

func TestDrawerRequiresLoadedContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<div class="drawer-mask"></div><aside data-drawer><div data-drawer-body aria-busy="true"></div></aside>`)
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true})
	checkUI(t, err)
	defer s.Close()
	checkUI(t, s.Navigate(server.URL))
	ready, err := browser.Eval[bool](s, overlayReady("抽屉"))
	checkUI(t, err)
	if ready {
		t.Fatal("抽屉显示遮罩、仍在加载，不能算作打开成功")
	}
	_, err = browser.Eval[bool](s, `(function(){
		const body = document.querySelector('[data-drawer-body]');
		body.removeAttribute('aria-busy');
		body.innerHTML = '<form data-drawer-fragment><input type="text"></form>';
		return true;
	})()`)
	checkUI(t, err)
	checkUI(t, s.WaitFor(overlayReady("抽屉"), uiWait))
}
