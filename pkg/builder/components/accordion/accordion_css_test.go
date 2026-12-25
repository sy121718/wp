package accordion

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func accordionCSSFor(p *Props) string {
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	return b.String()
}

func TestAccordionCSSOptionalHeadRules(t *testing.T) {
	plain := accordionCSSFor(&Props{})
	for _, notWant := range []string{"#fafafa", "flex-end", "font-size: 18px"} {
		if strings.Contains(plain, notWant) {
			t.Errorf("未设属性时不该出现 %q:\n%s", notWant, plain)
		}
	}

	styled := accordionCSSFor(&Props{BgColor: "#fafafa", TitleAlign: "right", TitleSize: "18px"})
	head := ".sky-c-t > .sky-accordion-item > .sky-accordion-head {"
	idx := strings.Index(styled, head)
	if idx < 0 {
		t.Fatalf("标题规则缺失:\n%s", styled)
	}
	rule := styled[idx:]
	bg := strings.Index(rule, "background: #fafafa;")
	jc := strings.Index(rule, "justify-content: flex-end;")
	fs := strings.Index(rule, "font-size: 18px;")
	if bg < 0 || jc < 0 || fs < 0 {
		t.Errorf("三个可选声明应全部产出（right 要翻成 flex-end）:\n%s", rule)
	}
	if !(bg < jc && jc < fs) {
		t.Errorf("可选声明的追加顺序应为 底色 → 对齐 → 字号，实际下标 %d/%d/%d:\n%s", bg, jc, fs, rule)
	}
}

func TestAccordionCSSBorderless(t *testing.T) {
	plain := accordionCSSFor(&Props{})
	if strings.Contains(plain, "borderless") {
		t.Errorf("未开无边框模式时不该产出相关规则:\n%s", plain)
	}
	full := accordionCSSFor(&Props{Borderless: true})
	for _, want := range []string{
		".sky-c-t.sky-accordion-borderless {\n  gap: 0;",
		".sky-c-t.sky-accordion-borderless > .sky-accordion-item > .sky-accordion-head {",
		".sky-c-t.sky-accordion-borderless > .sky-accordion-item > .sky-accordion-body {",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("产物缺少 %q\n%s", want, full)
		}
	}
}

func TestAccordionCSSZeroJS(t *testing.T) {
	out := accordionCSSFor(&Props{})
	for _, want := range []string{
		".sky-c-t > .sky-accordion-item > .sky-accordion-head > .sky-accordion-chevron {",
		".sky-c-t > .sky-accordion-item > .sky-accordion-head::-webkit-details-marker {",
		".sky-c-t > .sky-accordion-item[open] > .sky-accordion-head > .sky-accordion-chevron {\n  transform: rotate(180deg);",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	if !strings.Contains(out, "@media (hover: hover) {") {
		t.Errorf("标题悬停未进 (hover: hover) 桶:\n%s", out)
	}
}

func TestAccordionCSSInstanceBoundary(t *testing.T) {
	out := accordionCSSFor(&Props{Borderless: true})
	for _, line := range strings.Split(out, "\n") {
		selector := strings.TrimSpace(line)
		if !strings.HasPrefix(selector, ".sky-c-t") {
			continue
		}
		if selector == ".sky-c-t {" || selector == ".sky-c-t.sky-accordion-borderless {" {
			continue
		}
		if !strings.HasPrefix(selector, ".sky-c-t > .sky-accordion-item") && !strings.HasPrefix(selector, ".sky-c-t.sky-accordion-borderless > .sky-accordion-item") {
			t.Errorf("规则越过实例边界: %s", selector)
		}
		if strings.Contains(selector, " .sky-accordion-head") && !strings.Contains(selector, "> .sky-accordion-head") {
			t.Errorf("标题必须直接归属当前项: %s", selector)
		}
		if strings.Contains(selector, " .sky-accordion-chevron") && !strings.Contains(selector, "> .sky-accordion-head > .sky-accordion-chevron") {
			t.Errorf("箭头必须直接归属当前标题: %s", selector)
		}
	}
}

func TestAccordionCSSSemanticPalette(t *testing.T) {
	css := accordionCSSFor(&Props{Palette: core.PaletteWarning})
	if !strings.Contains(css, "var(--sky-c-warning, #f59e0b)") {
		t.Errorf("accordion 未应用 warning 语义色板:\n%s", css)
	}
	overridden := accordionCSSFor(&Props{Palette: core.PaletteWarning, ActiveColor: "#333"})
	if !strings.Contains(overridden, "#333") {
		t.Errorf("accordion 显式 ActiveColor 应覆盖语义色板:\n%s", overridden)
	}
}

func TestSingleChevron(t *testing.T) {
	css := accordionCSSFor(&Props{})
	if !strings.Contains(css, ".sky-accordion-head {\n  --ui-summary-marker: none;") || !strings.Contains(css, ".sky-accordion-head > .sky-accordion-chevron") {
		t.Fatal("应只显示折叠栏自身的箭头")
	}
}
