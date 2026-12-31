package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 与组件库默认实例一起编译，确保实际输出、特征登记和按需加载一致。
func TestFrontendControlAssets(t *testing.T) {
	set := crosscheckSet(t)
	for _, tc := range []struct{ name, props, required string }{
		{"userForms", "{}", "form-input btn btn-primary"},
		{"orderList", "{}", "form-input form-select form-textarea btn pagination-pages"},
		{"searchResults", "{}", "form-input btn btn-primary"},
		{"form", `{"fields":[{"type":"text","name":"who","label":"名字"},{"type":"textarea","name":"note","label":"说明"},{"type":"select","name":"size","label":"尺寸","options":[{"label":"大","value":"l"}]}]}`, "form-input form-select form-textarea btn btn-primary"},
		{"catalogExplorer", "{}", "btn"},
		{"cookiebanner", `{"text":"本站使用 Cookie","storageKey":"ck","acceptText":"同意","rejectText":"拒绝"}`, "btn btn-primary btn-secondary"},
		{"articleTags", `{"dataMode":"static","demoTags":"设计","showCopyLink":true}`, "btn btn-secondary btn-sm"},
		{"dialog", `{"trigger":"打开","title":"提示"}`, "btn btn-primary btn-ghost btn-icon"},
		{"bottomsheet", `{"trigger":"打开","title":"筛选"}`, "btn btn-primary btn-secondary"},
		{"card", `{"title":"卡片","label":"查看","buttonLink":"/shop"}`, "btn btn-primary"},
		{"infobox", `{"link":"/go","label":"查看","title":"标题"}`, "btn btn-primary"},
		{"infoboxcarousel", `{"items":[{"title":"卡片","buttonText":"查看","link":"/go"}]}`, "btn btn-primary"},
		{"deckstage", `{"items":[{"title":"卡片","buttonText":"详情","link":"/go"}]}`, "btn btn-primary"},
		{"productList", `{"quickView":true}`, "btn btn-primary btn-ghost btn-icon"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cp := crosscheckCompile(t, set, []*core.Node{probeNode("widget", "core."+tc.name, tc.props)}, WithProjectID("proj-controls"))
			scan := collectHTMLScan(cp.HTML)
			for _, class := range strings.Fields(tc.required) {
				if _, ok := scan.classes[class]; !ok {
					t.Errorf("缺少公共控件 %s，实际 %v", class, sortedFeatureKeys(scan.classes))
				}
			}
			assertFeatureCrosscheck(t, cp)
		})
	}
}

// 相同组件只在有操作入口时注入按钮基底，组件自身的作者色与尺寸仍按原层级生效。
func TestControlLayerOnlyWhenUsed(t *testing.T) {
	set := crosscheckSet(t)
	for _, tc := range []struct {
		name     string
		props    string
		controls bool
	}{
		{"纯内容", `{"title":"正文"}`, false},
		{"操作链接", `{"title":"正文","label":"详情","buttonLink":"/shop"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cp := crosscheckCompile(t, set, []*core.Node{probeNode("widget", "core.card", tc.props)})
			assertFeatureCrosscheck(t, cp)
			html := renderOrFatal(t, cp)
			if strings.Contains(html, ".wb-panel {") || strings.Contains(html, "wb-ui-enter") {
				t.Fatal("发布页不得携带检查器面板及其进场动效")
			}
			if strings.Contains(html, "@layer sky-base.controls {") != tc.controls || strings.Contains(html, ".btn-primary {") != tc.controls {
				t.Fatal("公共控件样式应按需置于组件基础层下")
			}
		})
	}
}
