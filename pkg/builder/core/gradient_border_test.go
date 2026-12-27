package core

import (
	"strings"
	"testing"
)

// 渐变边框曾用 border-image：border-collapse:collapse 的表格上规范规定它不渲染
// （表格正是这个功能的主场），而且 border-image 会把 border-radius 吃掉。
// 现在改成 ::after + 两层 mask 相减 —— 环画在元素外侧的伪元素上，
// 元素自身的 border / 背景 / 圆角 / 表格布局都不参与。这组用例锁住那条形状。

func gradientAdvanced() *AdvancedProps {
	return &AdvancedProps{Border: BorderProps{Gradient: "linear-gradient(90deg,#f43f5e,#3b82f6)"}}
}

func TestGradientBorderDrawsRingOnAfterElement(t *testing.T) {
	b := &CSSBuckets{}
	CompileAdvanced("n1", gradientAdvanced(), b)
	css := b.String()
	sel, ring := "."+NodeClass("n1"), "."+NodeClass("n1")+"::after"

	// 元素自身不再输出 border / border-image：渐变分支与纯色边框互斥。
	mustNoDecl(t, css, sel, "border")
	mustNoDecl(t, css, sel, "border-image")
	mustDecl(t, css, sel, "position", "relative")

	mustDecl(t, css, ring, "content", "\"\"")
	mustDecl(t, css, ring, "position", "absolute")
	mustDecl(t, css, ring, "inset", "0")
	mustDecl(t, css, ring, "padding", "2px") // 默认环宽
	mustDecl(t, css, ring, "background", "linear-gradient(90deg,#f43f5e,#3b82f6)")
	mustDecl(t, css, ring, "border-radius", "inherit")
	mustDecl(t, css, ring, "pointer-events", "none")
	mustDecl(t, css, ring, "mask-composite", "exclude")
	mustDecl(t, css, ring, "-webkit-mask-composite", "xor")

	// 两层遮罩必须带 content-box：少了它就是「整块盖满」，什么都看不见。
	mask, ok := declOf(t, css, ring, "mask")
	if !ok || strings.Count(mask, "linear-gradient(#fff 0 0)") != 2 || !strings.Contains(mask, "content-box") {
		t.Errorf("mask 必须两层且内层挖 content-box，实际 %q\n%s", mask, css)
	}
	webkitMask, ok := declOf(t, css, ring, "-webkit-mask")
	if !ok || !strings.Contains(webkitMask, "content-box") {
		t.Errorf("-webkit-mask 必须同样两层，实际 %q\n%s", webkitMask, css)
	}
}

func TestGradientBorderWidthDrivesRingPadding(t *testing.T) {
	a := gradientAdvanced()
	a.Border.Width = "4px"
	a.Border.Style = "dashed" // 渐变在场时样式与颜色不参与
	a.Border.Color = "#ff0000"
	b := &CSSBuckets{}
	CompileAdvanced("n1", a, b)
	css := b.String()
	ring := "." + NodeClass("n1") + "::after"

	mustDecl(t, css, ring, "padding", "4px")
	for _, prop := range []string{"border", "border-style", "border-color", "border-width"} {
		mustNoDecl(t, css, "."+NodeClass("n1"), prop)
	}
}

func TestGradientBorderFlowAnimatesTheRing(t *testing.T) {
	a := &AdvancedProps{Border: BorderProps{
		Gradient: "conic-gradient(30deg, #f43f5e, #3b82f6)",
		Flow:     true,
	}}
	b := &CSSBuckets{}
	CompileAdvanced("n1", a, b)
	css := b.String()
	sel, ring := "."+NodeClass("n1"), "."+NodeClass("n1")+"::after"

	// 动画必须挂在 ::after 上：挂在元素上动的是元素的 background，环还是静的。
	mustDecl(t, css, ring, "animation", "sky-border-flow 3s linear infinite")
	mustNoDecl(t, css, sel, "animation")

	// 流动靠 --sky-flow-angle 推进；作者写的裸角度让位给变量（并存会让整条值非法）。
	mustDecl(t, css, ring, "background", "conic-gradient(from var(--sky-flow-angle, 0deg), #f43f5e, #3b82f6)")

	// 写了 from 的写法同样换成变量，不留下第二个起始角。
	a.Border.Gradient = "conic-gradient(from 45deg, #f43f5e, #3b82f6)"
	b2 := &CSSBuckets{}
	CompileAdvanced("n2", a, b2)
	mustDecl(t, b2.String(), "."+NodeClass("n2")+"::after", "background",
		"conic-gradient(from var(--sky-flow-angle, 0deg), #f43f5e, #3b82f6)")

	// 关键帧与 @property 仍然要登记，否则变量不可动画。
	if !strings.Contains(css, "sky-border-flow") || !strings.Contains(css, "--sky-flow-angle") {
		t.Errorf("流动需要 @property 与关键帧登记\n%s", css)
	}
}

// 不流动时不接变量：静态 conic 保持作者原文。
func TestStaticGradientKeepsAuthorText(t *testing.T) {
	a := &AdvancedProps{Border: BorderProps{Gradient: "conic-gradient(30deg, #f43f5e, #3b82f6)"}}
	b := &CSSBuckets{}
	CompileAdvanced("n1", a, b)
	css := b.String()
	ring := "." + NodeClass("n1") + "::after"

	mustDecl(t, css, ring, "background", "conic-gradient(30deg, #f43f5e, #3b82f6)")
	mustNoDecl(t, css, ring, "animation")
}

// 纯色边框路径不受影响：没有渐变就不该有 ::after 规则。
func TestPlainBorderStillUsesBorderShorthand(t *testing.T) {
	b := &CSSBuckets{}
	CompileAdvanced("n1", &AdvancedProps{Border: BorderProps{Color: "#ff0000"}}, b)
	css := b.String()
	sel := "." + NodeClass("n1")

	mustDecl(t, css, sel, "border", "var(--sky-border-width, 1px) solid #ff0000")
	if strings.Contains(css, "::after") {
		t.Errorf("纯色边框不该产生 ::after 规则\n%s", css)
	}
}

// 全空的边框（spacer 这类组件）不产生任何边框声明 ——
// 用户报的「设置 0 还有一圈黑线」是画布选中轮廓，不是这里；这条防的是编译端自己冒出来的边框。
func TestEmptyBorderEmitsNothing(t *testing.T) {
	b := &CSSBuckets{}
	CompileAdvanced("n1", &AdvancedProps{Border: BorderProps{Width: "0"}}, b)
	css := b.String()
	sel := "." + NodeClass("n1")

	// Width 为 "0" 属于显式设定（IsSet），输出 border: 0 ... 是合法的清零。
	if v, ok := declOf(t, css, sel, "border"); ok && !strings.HasPrefix(v, "0 ") {
		t.Errorf("宽度 0 应编译为清零边框，实际 %q", v)
	}
	if strings.Contains(css, "::after") {
		t.Errorf("没有渐变时不该出现 ::after\n%s", css)
	}
}
