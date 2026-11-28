package counter

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 整数模式的计数动画靠 @property 注册 <integer> 才能平滑插值：descriptor 缺分号时
// 浏览器丢弃整条规则，--sky-count 不注册，计数从 0 直接跳到终值（实测见批 1a 报告）。
func TestCounterCSSCounterMode(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{End: 100}, &b)
	out := b.String()
	for _, want := range []string{
		"@keyframes sky-counter-run {",
		"from { --sky-count: var(--sky-counter-from) }",
		"to { --sky-count: var(--sky-counter-to) }",
		"counter-reset: wpcount var(--sky-count);",
		"content: counter(wpcount);",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	// 进度必须由 animation-duration 掌控。实测：view() 时间线驱动时 2s 与 0.2s 的
	// --sky-count 采样序列逐点相同（duration 对进度零影响），且首屏元素在 view() 下
	// t=0 即 finished —— 作者填的「动画时长」在整数模式完全无效。
	for _, bad := range []string{"animation-timeline", "animation-range"} {
		if strings.Contains(out, bad) {
			t.Errorf("整数模式不该用 %s 驱动进度（动画时长会失效）:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "animation: sky-counter-run var(--sky-counter-duration) linear both;") {
		t.Errorf("计数动画未接到 duration 变量:\n%s", out)
	}

	if strings.Contains(out, "@property") {
		t.Errorf("@property 不该混进基础样式:\n%s", out)
	}
	// 注册块的每条 descriptor 必须带分号，否则整条 @property 非法（变量不注册）。
	const wantProperty = "@property --sky-count {\n  syntax: \"<integer>\";\n  initial-value: 0;\n  inherits: false;\n}"
	if !strings.Contains(b.TopLevelCSS(), wantProperty) {
		t.Errorf("@property 注册块缺失或形态不符（descriptor 需带分号）:\n%s", b.TopLevelCSS())
	}

	var d core.CSSBuckets
	compileCSS("t", &Props{End: 99.5, Decimals: 2}, &d)
	if strings.Contains(d.String(), "sky-counter-run") || d.TopLevelCSS() != "" {
		t.Errorf("小数位模式不该产出 CSS 计数三件套:\n%s\n%s", d.String(), d.TopLevelCSS())
	}
}

func TestCounterCSSValues(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{End: 1}, &b)
	out := b.String()
	for _, want := range []string{"justify-content: center;", "font-size: 2rem;", "color: inherit;"} {
		if !strings.Contains(out, want) {
			t.Errorf("缺省值 %q 缺失:\n%s", want, out)
		}
	}

	var c core.CSSBuckets
	compileCSS("t", &Props{Start: 10, End: 500, Align: "left", FontSize: "3rem", Color: "#f00", Duration: 4}, &c)
	styled := c.String()
	for _, want := range []string{"justify-content: left;", "font-size: 3rem;", "color: #f00;", "--sky-counter-from: 10;", "--sky-counter-to: 500;", "--sky-counter-duration: 4s;"} {
		if !strings.Contains(styled, want) {
			t.Errorf("产物缺少 %q\n%s", want, styled)
		}
	}
}

// 标签在根元素内部之后必须独占一行且跟随根元素的几何：容器换行 + 标签满行。
func TestCounterCSSRootWrapsLabel(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Label: "累计"}, &b)
	out := b.String()
	for _, want := range []string{"flex-wrap: wrap;", "row-gap: 0;"} {
		if !strings.Contains(out, want) {
			t.Errorf("根容器缺少 %q（标签换行后不能把数字挤成两行）:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "flex: 1 0 100%;") {
		t.Errorf("标签未占满一行:\n%s", out)
	}
}

// Advanced 的宽度 / 隐藏作用在根元素上，标签必须是根作用域内的后代，
// 不能靠全局 .sky-counter-label 兜底（那样宽度与隐藏对标签无效 —— B16）。
func TestCounterCSSLabelScoped(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	out := b.String()
	const want = ".sky-c-t .sky-counter-label {"
	if !strings.Contains(out, want) {
		t.Errorf("标签规则未收进根作用域，缺少 %q\n%s", want, out)
	}
	if strings.Contains(out, "div.sky-c-t-label") {
		t.Errorf("标签规则仍按根元素之外的兄弟选择器拼选择器:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), ".sky-counter-label") {
			t.Errorf("仍有无作用域的全局标签规则（会命中同页所有计数器的标签）: %q", line)
		}
	}
}
