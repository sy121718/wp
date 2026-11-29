package expandsearch

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// CSS 输出必须带作用域、宽度/时长变量、令牌兜底与 hover 桶；触屏反馈走独立桶。
func TestCompileCSS(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	out := b.String()
	for _, want := range []string{
		".sky-c-t {",
		".sky-c-t .sky-es-trigger {",
		".sky-c-t .sky-es-form {",
		".sky-c-t .sky-es-input {",
		"width: min(100%, 320px);",
		"transition: width 450ms ease;",
		"border-radius: var(--sky-radius-pill, 9999px);",
		"background: var(--sky-c-surface, #fff);",
		"color: var(--sky-c-text, #111827);",
		"@media (hover: hover) {\n  .sky-c-t .sky-es-trigger:hover",
		"@media (hover: none) {\n  .sky-c-t .sky-es-trigger:active",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("CSS 产物缺少 %q\n%s", want, out)
		}
	}
	// hover 提亮只在 hover 桶里出现，裸写会让触屏粘住高亮。
	if strings.Contains(strings.Split(out, "@media (hover: hover)")[0], ".sky-es-trigger:hover") {
		t.Errorf("悬停规则必须包在 @media (hover: hover) 里:\n%s", out)
	}
}

func TestCompileCSSCustomValues(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Width: "480px", Duration: 900}, &b)
	out := b.String()
	for _, want := range []string{"width: min(100%, 480px);", "transition: width 900ms ease;"} {
		if !strings.Contains(out, want) {
			t.Errorf("自定义值未进入 CSS: %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "320px") || strings.Contains(out, "450ms") {
		t.Errorf("自定义值不应残留缺省值:\n%s", out)
	}
}

// 组件自己的关键帧名不能撞已有组件；本组件用过渡而非关键帧，产物里不该出现新帧名。
func TestCSSNoBareColorsOutsideFallback(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	out := b.String()
	// 兜底色值都写在 var(<token>, <fallback>) 里；裸写会跟随不了主题。
	for _, line := range strings.Split(out, "\n") {
		s := strings.TrimSpace(line)
		if !strings.Contains(s, "#") {
			continue
		}
		if !strings.Contains(s, "var(--sky-") {
			t.Errorf("裸色值（应写成令牌兜底）: %q", s)
		}
	}
}
