package templates

import (
	"regexp"
	"strings"
	"testing"
)

var renderedInlineStyleRe = regexp.MustCompile(`(?i)(?:^|[\s"'])style\s*=`)

// TestControlPlanePagesRenderWithoutInlineStyle 断言控制面关键页面实际渲染结果
// 不再包含 style="" 属性或 <style> 标签（CSP 已去掉 unsafe-inline）。
func TestControlPlanePagesRenderWithoutInlineStyle(t *testing.T) {
	articleEditData := groupDData(map[string]any{
		"title": "编辑文章", "IsNew": false, "EditUnavailable": false, "ListURL": "/admin/articles",
		"Form":  map[string]any{"ProjectID": "pr1", "ID": "a1", "Slug": "summer", "Title": "夏季新品", "Revision": "3", "UpdatedAt": "2026-12-05"},
		"Score": l10nTestScore{OK: false}, "Err": map[string]any{"Key": "", "Fallback": ""}, "ImportHint": map[string]any{"Key": "", "Fallback": ""},
		"L10n": l10nEditorFacts(false),
	})
	themeData := themeRenderData(t, &themeSettingsViewData{
		Title: "主题设置", ThemeID: "t-1", ThemeName: "默认主题", ProjectID: "p1",
		ThemeSettingsJSON: `{"colors":{"primary":"#123456"}}`,
		Groups: []themeFieldGroupView{{
			TitleKey: "admin.theme_settings.group.colors", TitleFallback: "颜色",
			Fields: []themeFieldView{{
				LabelKey: "admin.theme_settings.field.pcolor", LabelFallback: "主色",
				Path: "colors.primary", Name: "colors.primary", Kind: "color", Value: "#123456",
			}},
		}},
	})
	cases := []struct {
		name string
		tpl  string
		data any
	}{
		{"登录页", "admin/login.html", map[string]any{
			"lang": "zh-CN", "csrf_token": "test-csrf", "t": TranslateFunc("zh-CN"),
		}},
		{"仪表盘", "admin/dashboard", adminShellData()},
		{"商品列表页", "admin/products", productCatalogData(map[string]any{
			"SelectedProject": "pr1", "Err": "", "Projects": groupDProjects(),
		})},
		{"优惠券抽屉", "admin/order/drawers/coupon_form.html", groupDData(map[string]any{
			"HasCoupon": false, "SelectedProject": "pr1", "CancelHref": "/admin/coupons?project=pr1",
		})},
		{"主题设置页", "admin/project/theme_settings", themeData},
		{"文章编辑页", "admin/content/article_edit", articleEditData},
		{"工作台布局", "workbench/layout", map[string]any{
			"title": "控件检查", "csrf_token": "test", "jsVer": "test",
			"isBlock": false, "isTemplate": false, "previewQS": "",
			"pageId": "test-page", "document": `{}`, "meta": `{}`, "schemas": `{}`,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := render(t, groupDSet(t), tc.tpl, tc.data, groupDRenderScope())
			if err != nil {
				t.Fatalf("%s 渲染失败: %v", tc.tpl, err)
			}
			if loc := renderedInlineStyleRe.FindStringIndex(out); loc != nil {
				line := strings.Count(out[:loc[0]], "\n") + 1
				t.Fatalf("%s 第 %d 行仍输出内联 style 属性: %s", tc.tpl, line, snippetAround(out, loc[0]))
			}
			if strings.Contains(strings.ToLower(out), "<style") {
				t.Fatalf("%s 仍输出 <style> 标签", tc.tpl)
			}
		})
	}
}

func snippetAround(s string, pos int) string {
	start := pos - 40
	if start < 0 {
		start = 0
	}
	end := pos + 80
	if end > len(s) {
		end = len(s)
	}
	return s[start:end]
}
