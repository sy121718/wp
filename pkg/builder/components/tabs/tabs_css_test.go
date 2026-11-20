package tabs

import (
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func tabsCSSFor(p *Props) string {
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	return b.String()
}

func itoa(i int) string { return strconv.Itoa(i) }

func TestTabsCSSEachExpansion(t *testing.T) {
	out := tabsCSSFor(&Props{Tabs: []Tab{{Label: "A"}, {Label: "B"}, {Label: "C"}}})
	for i := range 3 {
		want := ".sky-c-t:has(> .sky-tabs-nav > input:nth-of-type(" + itoa(i+1) + "):checked) > .sky-tab-panel[data-index=\"" + itoa(i) + "\"] {\n  display: block;"
		if !strings.Contains(out, want) {
			t.Errorf("缺少本实例第 %d 个面板的显隐规则：%q", i, want)
		}
	}
}

func TestTabsCSSActiveColor(t *testing.T) {
	full := tabsCSSFor(&Props{Tabs: []Tab{{Label: "A"}, {Label: "B"}}, ActiveColor: "#f00"})
	if !strings.Contains(full, ".sky-c-t > .sky-tabs-nav > input:checked + label {\n  background: #f00;") {
		t.Error("激活色未作用于当前选中 radio 的相邻标签")
	}
}

func TestTabsCSSVerticalAndAlign(t *testing.T) {
	plain := tabsCSSFor(&Props{Tabs: []Tab{{Label: "A"}}})
	if !strings.Contains(plain, "justify-content: flex-start;") {
		t.Errorf("默认左对齐缺失:\n%s", plain)
	}
	if strings.Contains(plain, "sky-tabs-vertical") {
		t.Errorf("未开竖向时不该产出竖向规则:\n%s", plain)
	}
	right := tabsCSSFor(&Props{Tabs: []Tab{{Label: "A"}}, NavAlign: "right", Vertical: true})
	if !strings.Contains(right, "justify-content: flex-end;") {
		t.Errorf("右对齐应翻成 flex-end:\n%s", right)
	}
	for _, want := range []string{".sky-c-t.sky-tabs-vertical {", ".sky-c-t.sky-tabs-vertical .sky-tabs-nav {", ".sky-c-t.sky-tabs-vertical .sky-tab-panel {"} {
		if !strings.Contains(right, want) {
			t.Errorf("竖向规则缺少 %q\n%s", want, right)
		}
	}
}

func TestTabsCSSKeyframes(t *testing.T) {
	out := tabsCSSFor(&Props{Tabs: []Tab{{Label: "A"}}})
	if !strings.Contains(out, "@keyframes sky-tabs-fade {") {
		t.Errorf("渐显关键帧缺失:\n%s", out)
	}
	if strings.Contains(out, "{{") || strings.Contains(out, "&") {
		t.Errorf("产物里残留占位或未替换的作用域前缀:\n%s", out)
	}
}
