package builder

import (
	"strings"
	"testing"
)

// TestHandoffPageQuality 验证交接包第 2 项的编译层契约：
// 长文案、非人民币币种（$/€/USD/JPY）、预览与发布关键结构一致性、单一 H1、SEO 元信息与原生组件可编辑属性。
func TestHandoffPageQuality(t *testing.T) {
	set := frontendComponentSet(t)
	longDesc := strings.Repeat("用于验证多栏与窄屏换行的工业循环泵工况说明文本，不包含未声明的认证或保修承诺。", 8)
	raw := `{
		"settings": {
			"layout": { "mode": "full" },
			"seo": {
				"title": "Handoff Cross-Industry Check",
				"description": "Verify non-CNY pricing, long copy wrapping, single H1, and preview/publish parity.",
				"focusKeyword": "pricing parity"
			}
		},
		"root": [
			{
				"id": "sec-hero",
				"type": "core.container",
				"props": { "layout": { "direction": "column" } },
				"children": [
					{ "id": "hd-1", "type": "core.heading", "props": { "tag": "h1", "text": "Cloud Plans & Pump Specs" } },
					{ "id": "tx-long", "type": "core.text", "props": { "text": "` + longDesc + `" } }
				]
			},
			{
				"id": "pt-usd",
				"type": "core.pricingtoggle",
				"props": {
					"monthlyLabel": "Monthly",
					"yearlyLabel": "Yearly",
					"defaultPeriod": "monthly",
					"pricePrefix": "",
					"monthlyPeriodText": "/mo",
					"yearlyPeriodText": "/yr",
					"columns": 3,
					"plans": [
						{ "name": "Starter", "monthlyPrice": "$29", "yearlyPrice": "$290", "features": "3 sites;Basic SSL" },
						{ "name": "Pro", "monthlyPrice": "€99", "yearlyPrice": "€990", "features": "10 sites;Priority email" },
						{ "name": "JP Plan", "monthlyPrice": "JPY 4800", "yearlyPrice": "JPY 48000", "features": "Custom domain;Audit log" }
					]
				}
			},
			{
				"id": "gm-spec",
				"type": "core.glassmetrics",
				"props": {
					"columns": 2,
					"items": [
						{ "title": "P20 流量", "value": "20 m³/h" },
						{ "title": "P40 功率", "value": "2.2 kW" }
					]
				}
			},
			{
				"id": "faq-1",
				"type": "core.faq",
				"props": {
					"items": [
						{ "question": "是否提供未声明的免费试用？", "answer": "请向现场人员确认。" },
						{ "question": "如何查询 P40 扬程？", "answer": "见参数清单。" }
					]
				}
			}
		]
	}`

	page, err := ParsePage([]byte(raw))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}

	preview, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePreview))
	if err != nil {
		t.Fatalf("Compile preview: %v", err)
	}
	publish, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
	if err != nil {
		t.Fatalf("Compile publish: %v", err)
	}

	for _, tc := range []struct {
		mode string
		cp   *CompiledPage
	}{
		{"preview", preview},
		{"publish", publish},
	} {
		h := tc.cp.HTML
		if got := strings.Count(h, "<h1"); got != 1 {
			t.Errorf("%s expected exactly 1 <h1>, got %d", tc.mode, got)
		}
		for _, want := range []string{"$29", "$290", "€99", "JPY 4800", "20 m³/h", "2.2 kW", "Cloud Plans &amp; Pump Specs"} {
			if !strings.Contains(h, want) {
				t.Errorf("%s missing %q", tc.mode, want)
			}
		}
		if page.Settings.SEO.Title != "Handoff Cross-Industry Check" || page.Settings.SEO.FocusKeyword != "pricing parity" {
			t.Errorf("%s SEO fields lost: %+v", tc.mode, page.Settings.SEO)
		}
		head := BuildSEOHeadWithOptions(SEO{
			Title:       page.Settings.SEO.Title,
			Description: page.Settings.SEO.Description,
		}, "/ai-handoff-check", "", "", "Home", nil, SEOHeadOptions{SiteName: "Handoff", BaseURL: "https://example.test"})
		if !strings.Contains(head, "Handoff Cross-Industry Check") || !strings.Contains(head, "Verify non-CNY pricing") {
			t.Errorf("%s SEO head missing expected title/description: %s", tc.mode, head)
		}
		for _, bad := range []string{"¥$29", "¥€99", "¥JPY"} {
			if strings.Contains(h, bad) {
				t.Errorf("%s unexpectedly prepended RMB symbol: %q", tc.mode, bad)
			}
		}
		if !strings.Contains(h, "data-pricing-toggle") || !strings.Contains(h, "data-glassmetrics") {
			t.Errorf("%s missing interactive component markers", tc.mode)
		}
	}

	// 回归断言：pricingtoggle 价格文本若已包含 /月、/年 后缀，编译期自动去重，不输出 "$19/月 /月"
	dupPage, err := ParsePage([]byte(`{
		"settings": { "layout": { "mode": "full" } },
		"root": [{
			"id": "pt-dup",
			"type": "core.pricingtoggle",
			"props": {
				"monthlyPeriodText": "/月",
				"yearlyPeriodText": "/年",
				"pricePrefix": "",
				"plans": [{ "name": "Starter", "monthlyPrice": "$19/月", "yearlyPrice": "$190/年", "features": "1 个站点" }]
			}
		}]
	}`))
	if err != nil {
		t.Fatalf("ParsePage dupPage: %v", err)
	}
	for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
		cp, err := Compile(dupPage, WithComponentSet(set), WithCompileMode(mode))
		if err != nil {
			t.Fatalf("Compile dupPage %v: %v", mode, err)
		}
		if strings.Contains(cp.HTML, "$19/月") || strings.Contains(cp.HTML, "$190/年") {
			t.Errorf("mode %v did not strip duplicate period suffix from price value: %s", mode, cp.HTML)
		}
		if !strings.Contains(cp.HTML, "$19") || !strings.Contains(cp.HTML, "$190") {
			t.Errorf("mode %v lost price value: %s", mode, cp.HTML)
		}
	}
}
