package builder

import (
	"strings"
	"testing"
)

func TestControlStyleDependencies(t *testing.T) {
	src := fullUICSS(t)
	for _, tc := range []struct {
		name, markup, want string
		exclude            []string
	}{
		{"普通表单", `<input class="form-input"><button class="btn btn-primary">确定</button>`, ".form-input", []string{".wbc>", ".media-field-row", ".input-group", ".wb-tl-tool-body", "[data-scrub-active", ".wb-count-ring", ".wb-push-range", ".wb-gauge"}},
		{"按钮", `<button class="btn"></button>`, ".btn-primary", []string{".input-group", ".wb-tl-tool-body", ".form-group", ".wb-gauge"}},
		{"下拉", `<select class="form-select"></select>`, ".form-select", []string{".input-group", ".wb-tl-tool-body"}},
		{"增强下拉", `<select class="form-select" data-ui-select></select>`, "[popover].wbs-menu", nil},
		{"组合输入", `<div class="input-group"><input class="form-input"></div>`, ".input-group>.form-input", nil},
		{"颜色容器", `<div class="wbc"><input class="form-input"></div>`, ".wbc>.form-input", nil},
		{"颜色行为", `<div data-color-field></div>`, ".wbc>.form-input", nil},
		{"媒体字段", `<div class="media-field-row"><input class="form-input"></div>`, ".media-field-row .form-input", nil},
		{"主题切换", `<button data-theme-toggle></button>`, "wb-theme-spin", []string{".form-group", ".wb-push-range", ".wb-gauge"}},
		{"密码按钮", `<input class="form-input"><button data-password-show></button>`, "wb-eye-blink", []string{".wb-push-range", ".wb-gauge"}},
		{"控件减弱动效", `<div data-wb-dropzone></div>`, ".wb-pr-input::-webkit-slider-thumb,.wb-al-btn", []string{".wb-gauge"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			css, _, err := documentUIAssets(collectHTMLScan(tc.markup), src, nil, false, true)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(css, tc.want) {
				t.Errorf("缺少 %s", tc.want)
			}
			for _, s := range tc.exclude {
				if strings.Contains(css, s) {
					t.Errorf("无关控件 %s 被子项带入", s)
				}
			}
			t.Logf("控件样式 %d 字节", len(css))
		})
	}
}

func TestFormStyleSections(t *testing.T) {
	src := fullUICSS(t)
	// 每段取一个只出现一次的选择器，同时校验按需选择、去重与层叠顺序。
	sections := []string{".form-group", ".wb-stepper", ".wb-guarded-switch", ".wb-push-range", ".wb-gauge", ".form-row"}
	for _, tc := range []struct {
		name, markup, want string
	}{
		{"原生输入", `<input class="form-input">`, ""},
		{"原生勾选", `<label class="checkbox is-empty"><input type="checkbox"></label>`, ""},
		{"增强下拉", `<select data-ui-select class="form-select"></select>`, ""},
		{"拖拽行为", `<input data-wb-scrub>`, ".wb-stepper"},
		{"步进类名", `<div class="wb-stepper"></div>`, ".wb-stepper"},
		{"就地编辑行为", `<div data-wb-inline-edit></div>`, ".wb-guarded-switch"},
		{"字数环类名", `<div class="wb-count-ring"></div>`, ".wb-guarded-switch"},
		{"拖放行为", `<div data-wb-dropzone></div>`, ".wb-push-range"},
		{"比例锁类名", `<div class="wb-aspect-lock"></div>`, ".wb-push-range"},
		{"微图表行为", `<div data-wb-forecast></div>`, ".wb-gauge"},
		{"仪表类名", `<div class="wb-gauge"></div>`, ".wb-gauge"},
		{"多个同类与跨段控件", `<div class="wb-gauge" data-wb-gauge></div><i data-wb-donut></i><i data-wb-private></i><i data-wb-seg></i><i class="wb-chip"></i>`, ".wb-stepper .wb-guarded-switch .wb-push-range .wb-gauge"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			css, _, err := documentUIAssets(collectHTMLScan(tc.markup), src, nil, false, true)
			if err != nil {
				t.Fatal(err)
			}
			for _, rule := range []string{".form-input:focus-visible", ".form-input[aria-invalid", "summary::after", ".checkbox", ".ui-switch"} {
				if !strings.Contains(css, rule) {
					t.Errorf("缺少原生表单规则 %s", rule)
				}
			}
			last := -1
			for _, selector := range sections {
				rule := selector + "{"
				want := 0
				if selector == ".form-group" || selector == ".form-row" || strings.Contains(tc.want, selector) {
					want = 1
				}
				if got := strings.Count(css, rule); got != want {
					t.Errorf("%s 出现 %d 次，期望 %d 次", rule, got, want)
				}
				if pos := strings.Index(css, rule); pos >= 0 {
					if pos <= last {
						t.Errorf("%s 的层叠次序发生变化", rule)
					}
					last = pos
				}
			}
		})
	}
}
