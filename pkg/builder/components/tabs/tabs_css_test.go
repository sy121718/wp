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
	for _, want := range []string{".sky-c-t.sky-tabs-vertical {", ".sky-c-t.sky-tabs-vertical > .sky-tabs-nav {", ".sky-c-t.sky-tabs-vertical > .sky-tab-panel {"} {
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

func TestTabsCSSOwnsOnlyDirectControls(t *testing.T) {
	out := tabsCSSFor(&Props{Tabs: []Tab{{Label: "甲"}, {Label: "乙"}}, Vertical: true})
	for _, selector := range []string{
		".sky-c-t > .sky-tabs-nav > .sky-tabs-radio:focus-visible + .sky-tabs-tab {",
		".sky-c-t > .sky-tabs-nav {",
		".sky-c-t > .sky-tabs-nav > label {",
		".sky-c-t > .sky-tabs-nav > label:hover",
		".sky-c-t > .sky-tabs-nav > label:active",
		".sky-c-t > .sky-tab-panel {",
		".sky-c-t.sky-tabs-vertical > .sky-tabs-nav > label {",
	} {
		if !strings.Contains(out, selector) {
			t.Errorf("缺少当前实例直系规则 %q", selector)
		}
	}
	for _, selector := range []string{".sky-c-t .sky-tabs-", ".sky-c-t .sky-tab-panel", ".sky-c-t.sky-tabs-vertical .sky-"} {
		if strings.Contains(out, selector) {
			t.Errorf("规则会污染嵌套实例 %q", selector)
		}
	}
}

func TestTabsCSSUsesOwnWidthForNarrowVertical(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Tabs: []Tab{{Label: "甲"}}, Vertical: true}, &b)
	for _, rule := range []string{"container-type: inline-size;", "grid-template-columns: 140px minmax(0, 1fr);"} {
		if !strings.Contains(b.String(), rule) {
			t.Errorf("缺少自身容器布局 %q", rule)
		}
	}
	query := b.ContainerQueryCSS()
	for _, rule := range []string{"@container (width < 336px)", ".sky-c-t.sky-tabs-vertical > .sky-tabs-nav {", ".sky-c-t.sky-tabs-vertical > .sky-tab-panel {", "grid-column: 1 / -1;", "flex-direction: row;"} {
		if !strings.Contains(query, rule) {
			t.Errorf("缺少窄容器直系布局 %q", rule)
		}
	}
	if strings.Contains(query, ".sky-c-t.sky-tabs-vertical {") {
		t.Error("容器查询不得选择容器自身")
	}
	var horizontal core.CSSBuckets
	compileCSS("t", &Props{Tabs: []Tab{{Label: "甲"}}}, &horizontal)
	if horizontal.ContainerQueryCSS() != "" {
		t.Error("横排实例不产出竖排回退规则")
	}
}

func TestTabsSegmentedLightActiveContrast(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{
		NavStyle:    "segmented",
		ActiveColor: "#FFFFFF",
		Tabs:        []Tab{{Label: "One"}},
	}, &b)
	if out := b.String(); !strings.Contains(out, "color: #111827;") {
		t.Fatalf("浅色激活底色应自动切换深色文字以保证对比度:\n%s", out)
	}
}

func TestTabsStagePreset(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{
		Tabs:        []Tab{{Label: "100+ Biomarkers"}, {Label: "Biological Age"}},
		NavStyle:    "stage",
		ActiveColor: "#FC5F2B",
	}, &b)
	out := b.String()
	for _, want := range []string{
		"grid-template-columns: minmax(200px, 300px) minmax(0, 1fr);",
		"@keyframes sky-tabs-stage {",
		"border-color: #FC5F2B;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stage 预设缺少 %q\n%s", want, out)
		}
	}
	if !strings.Contains(b.ContainerQueryCSS(), "@container (width < 560px)") {
		t.Errorf("stage 预设缺少窄容器回退查询:\n%s", b.ContainerQueryCSS())
	}
}
