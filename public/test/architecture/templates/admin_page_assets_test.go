package templates

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

// 公共入口只承担共享能力。业务脚本随真实控件挂载，局部替换也走同一登记表。
func TestAdminPageAssetOwnership(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	bundle := read("src/js/admin-ui-bundle.ts")
	lazy := read("src/js/ui/admin-lazy.ts") + read("src/js/ui/dashboard-home.ts")
	for _, name := range []string{"dashboard-home", "home-workbench.bundle", "analytics-view", "product-category-tree", "product-preview", "product-tag-hits", "product-display", "navigation-preview", "menu-parent", "dashboard-counters", "translation-slots", "discount-rows"} {
		url := "js/ui/" + name + ".js"
		source := "/" + name + ".ts"
		if name == "home-workbench.bundle" {
			source = "/home-workbench/"
		}
		if strings.Contains(bundle, source) || !strings.Contains(lazy, "/static/"+url) {
			t.Errorf("%s 必须按控件加载", name)
		}
		if _, err := AssetFile(url); err != nil {
			t.Error(err)
		}
	}
	controls := read("../../pkg/view/ui/src/js/ui/lazy-controls.ts")
	for _, name := range []string{"priority_toolbar", "preview-thumb", "preview-zoom", "tree-table", "token_search", "sse_zone", "rich-editor-boot"} {
		if strings.Contains(bundle, "/"+name+".ts") || !strings.Contains(controls, "/static/js/ui/"+name+".js") {
			t.Errorf("%s 应由基础控件按需加载", name)
		}
	}
	global := uiCssStripComments(themeCssSource(t) + "\n" + uiCssSource(t))
	layout := read("admin/layout.html")
	if strings.Contains(global, ".ai-fab-panel") || !strings.Contains(lazy, "/static/css/ai-fab.css") {
		t.Error("AI 悬浮面板样式应随首次交互加载")
	}
	for _, v := range []struct{ page, css, selector string }{
		{"admin/system/roles", "permissions", ".perm-tree"},
		{"admin/system/administrators", "permissions", ".role-pick"},
		{"admin/ai/mcp", "permissions", ".perm-picker"},
		{"admin/mail/mail_template_editor", "mail-canvas", ".mail-edge-tab"},
		{"admin/mail/mail_automation_canvas", "mail-canvas", ".mail-edge-tab"},
		{"admin/product/product_settings", "template-binding", ".template-bind-card"},
		{"admin/content/article_settings", "template-binding", ".template-bind-card"},
		{"admin/dashboard", "charts", ".compare-chart-stage"},
		{"admin/dashboard", "ai-workbench", ".ai-wb-"},
		{"admin/dashboard", "dashboard", ".dash-view-tab"},
		{"workbench/layout", "canvas-ai", "#wb-ai-draft"},
		{"admin/login", "login", ".login-remember"},
		{"admin/l10n/translation_editor", "translations", ".l10n-workbench"},
		{"admin/product/product_edit", "product-edit", ".custom-specs"},
		{"admin/product/product_pricing", "pricing", ".pricing-page"},
		{"admin/ai/providers", "ai-providers", ".ai-provider-body"},
		{"admin/system/datarules", "data-rules", ".datarule-editor"},
		{"admin/payment/settings", "payment-channels", ".payment-channel-grid"},
		{"admin/project/settings", "site-domains", ".sites-domains"},
		{"admin/project/theme_settings", "theme-preview", ".theme-preview-card"},
		{"admin/system/settings", "system-settings", ".appearance-grid"},
		{"admin/system/audit_logs", "system-audit", ".audit-stat-link"},
		{"admin/masterdata/masterdata_changes", "masterdata", ".masterdata-meta"},
		{"admin/purchase/sources", "purchase", ".source-page"},
		{"admin/navigation/navigation_new", "navigation", ".nav-source-group"},
	} {
		link := "/static/css/" + v.css + ".css"
		if strings.Contains(global, v.selector) || strings.Contains(layout, link) {
			t.Errorf("%s 泄漏到公共入口", v.selector)
		}
		if !strings.Contains(read(v.page+".html"), link) || !strings.Contains(readBackendStaticCSS(t, "static/css/"+v.css+".css"), v.selector) {
			t.Errorf("%s 缺少专属样式 %s", v.page, v.selector)
		}
	}
}

func TestAdminStackedTables(t *testing.T) {
	css := uiCssSource(t)
	for _, rule := range []string{".data-table.is-fixed :is(tbody td, thead th)", ".data-table.is-stacked thead { display: none; }", ".data-table.is-stacked tbody tr", "content: attr(data-label)"} {
		if !strings.Contains(css, rule) {
			t.Errorf("公共表格缺少 %s", rule)
		}
	}
	for path, classes := range map[string]string{
		"purchase/sources":              "is-fixed is-stacked",
		"purchase/purchases":            "is-fixed is-stacked with-labels",
		"masterdata/masterdata_changes": "is-fixed is-stacked with-labels",
		"product/product_pricing":       "pricing-rule-table is-stacked",
	} {
		raw, err := os.ReadFile("admin/" + path + ".html")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), classes) {
			t.Errorf("%s 未使用公共堆叠表格", path)
		}
	}
}

// 检查最终构建产物，避免静态依赖把整套组合区块重新带回首屏。
func TestEditorDefersPresetDocuments(t *testing.T) {
	entry, err := AssetFile("js/editor-app/bundle.min.js")
	if err != nil {
		t.Fatal(err)
	}
	presets, err := AssetFile("js/editor/starter-presets.js")
	if err != nil {
		t.Fatal(err)
	}
	ids := regexp.MustCompile(`["'](preset-[a-zA-Z0-9-]+)["']`).FindAllSubmatch(presets, -1)
	if len(ids) == 0 {
		t.Fatal("独立资源中未找到组合区块标识")
	}
	for _, id := range ids {
		if bytes.Contains(entry, id[1]) {
			t.Errorf("组合区块 %s 被打入画布入口，请检查静态 import", id[1])
		}
	}
}
