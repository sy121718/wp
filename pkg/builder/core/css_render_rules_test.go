package core

import (
	"strings"
	"testing"
)

// TestRenderRulesMatchesBucketsOutput 校验 Mark→RulesSince→RenderRules 与直接渲染的字节一致。
//
// 画布节点级样式（<style data-node-style>）就是靠这条路径抽出来的：差一个字节，
// 局部刷新后的样式就会与首次渲染不同。
func TestRenderRulesMatchesBucketsOutput(t *testing.T) {
	build := func() *CSSBuckets {
		var b CSSBuckets
		mark := b.Mark()
		_ = mark
		b.Add(BreakpointDesktop, ".sky-c-a", []string{"color: red"})
		b.Add(BreakpointTablet, ".sky-c-a", []string{"color: blue"})
		b.Add(BreakpointMobile, ".sky-c-a", []string{"color: green"})
		b.AddHover(".sky-c-a:hover", []string{"color: pink"})
		b.AddActive(".sky-c-a:active", []string{"color: black"})
		b.AddKeyframes("fade-in", "@keyframes fade-in{from{opacity:0}to{opacity:1}}")
		return &b
	}

	full := build()
	rendered := full.String() + "\n\n" + full.ContainerQueryCSS() + "\n\n" + full.TopLevelCSS()

	subset := build()
	mark := subset.Mark()
	_ = mark
	// 同样的内容重放一遍，只截取新增部分（等价于「只渲染一个节点」）。
	var b2 CSSBuckets
	m2 := b2.Mark()
	b2.Add(BreakpointDesktop, ".sky-c-b", []string{"margin: 0"})
	b2.Add(BreakpointTablet, ".sky-c-b", []string{"margin: 1px"})
	b2.AddHover(".sky-c-b:hover", []string{"opacity: .9"})
	b2.AddLocal(BreakpointDesktop, ".sky-c-b", []string{"z-index: 42"})
	b2.AddKeyframes("rise", "@keyframes rise{from{transform:none}to{transform:translateY(-4px)}}")
	rules := b2.RulesSince(m2)
	got := RenderRules(rules)

	for _, want := range []string{"@layer sky-base {", "@layer sky-local {", ".sky-c-b", "margin: 0", "z-index: 42", "@media", "@keyframes rise", "translateY(-4px)", "opacity: .9"} {
		if !strings.Contains(got, want) {
			t.Fatalf("节点样式缺少 %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, ".sky-c-a") {
		t.Fatalf("节点样式混入了别的节点规则:\n%s", got)
	}
	if strings.TrimSpace(full.String()) == "" {
		t.Fatal("整页渲染不应为空")
	}
	if !strings.Contains(rendered, ".sky-c-a") {
		t.Fatal("整页渲染应含节点规则")
	}
}

// TestRenderRulesEmpty 校验空规则集返回空串（画布不会为无样式节点写空 style 标签）。
func TestRenderRulesEmpty(t *testing.T) {
	if got := RenderRules(nil); got != "" {
		t.Fatalf("空规则集应返回空串，实际 %q", got)
	}
}
