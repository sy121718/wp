package icon

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestIconCSSRules(t *testing.T) {
	var b core.CSSBuckets
	testCompileGeometryCSS("t", &Props{IconName: "star"}, &b)
	out := b.String()
	for _, want := range []string{
		".sky-c-t {",
		"display: inline-flex",
		"line-height: 0",
		"width: 1.5em",
		"height: 1.5em",
		"color: currentColor",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	// 根元素本身就是 svg，后代补偿规则永不命中；尺寸只能有一个来源（几何层）。
	if strings.Contains(out, ".sky-c-t svg") {
		t.Errorf("不该出现后代 svg 选择器（根就是 svg，规则永不命中）:\n%s", out)
	}
	if n := strings.Count(out, "width: 1.5em"); n != 1 {
		t.Errorf("宽度声明应恰好一条（实际 %d 条）:\n%s", n, out)
	}
	if n := strings.Count(out, "height: 1.5em"); n != 1 {
		t.Errorf("高度声明应恰好一条（实际 %d 条）:\n%s", n, out)
	}

	var c core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "24px"}, Height: core.ResponsiveString{Desktop: "24px"}}, Color: "#f00"}, &c)
	out2 := c.String()
	if !strings.Contains(out2, "width: min(100%, 24px)") || !strings.Contains(out2, "color: #f00") {
		t.Errorf("自定义尺寸/颜色未生效:\n%s", out2)
	}
	if strings.Contains(out2, "1.5em") || strings.Contains(out2, "currentColor") {
		t.Errorf("自定义值生效时不该同时输出兜底值:\n%s", out2)
	}
}
