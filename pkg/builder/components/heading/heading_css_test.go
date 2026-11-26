package heading

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 副标题必须有可命中的样式规则。
//
// 历史上副标题是主标题的前置兄弟，后代选择器匹配不到它，于是颜色/字号/字重
// 全部静默失效；当时的解法是 :has() 反向限定。现在副标题与主标题一起放进
// sky-heading-wrap 容器，普通类选择器就能命中 —— 这里钉住「规则确实产出了」，
// 不钉具体写法（写死选择器会让结构演进时测试比实现还难改）。
func TestHeadingCSSSubtitleRulesEmitted(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "标题", Subtitle: "副题", SubtitleColor: "#ff0000", SubtitleFontSize: "14px"}, &b)
	out := b.String()
	for _, want := range []string{
		".sky-heading-wrap {",
		".sky-heading-sub {",
		"grid-template-columns",
		"color: #ff0000",
		"font-size: 14px",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("副标题样式缺少 %q:\n%s", want, out)
		}
	}
}

// 九宫格位置：九个位置类各自产出对应的 grid-area 规则。
func TestHeadingCSSSubtitlePositions(t *testing.T) {
	positions := []string{
		"top-left", "top-center", "top-right",
		"middle-left", "middle-center", "middle-right",
		"bottom-left", "bottom-center", "bottom-right",
	}
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "标题", Subtitle: "副题"}, &b)
	out := b.String()
	for _, pos := range positions {
		if !strings.Contains(out, ".sky-heading-sub-pos-"+pos+" {") {
			t.Errorf("缺少位置类 %q 的副标题规则:\n%s", pos, out)
		}
	}
}

// 未知位置值不拼类名（避免脏数据产出 .sky-heading-sub-pos-foo 这种死规则）。
func TestHeadingSubtitlePosRejectsUnknown(t *testing.T) {
	if got := subtitlePosOf("diagonal"); got != "" {
		t.Errorf("未知位置应返回空串，实际 %q", got)
	}
	if got := subtitlePosOf("  top-center  "); got != "top-center" {
		t.Errorf("前后空白应被裁剪，实际 %q", got)
	}
}

func TestHeadingCSSSegmentDelays(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "标题", TextAnim: "chars"}, &b)
	out := b.String()
	if n := strings.Count(out, ":nth-child("); n != 21 {
		t.Errorf("应为 21 条分段延迟规则，实际 %d 条:\n%s", n, out)
	}
	for _, want := range []string{
		".sky-c-t .sky-h-seg:nth-child(1) {\n  animation-delay: 0ms;",
		".sky-c-t .sky-h-seg:nth-child(2) {\n  animation-delay: 40ms;",
		".sky-c-t .sky-h-seg:nth-child(20) {\n  animation-delay: 760ms;",
		".sky-c-t .sky-h-seg:nth-child(n+21) {\n  animation-delay: 800ms;",
		"animation: sky-fade-in-up 0.6s ease backwards",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	var none core.CSSBuckets
	compileCSS("t", &Props{Text: "标题"}, &none)
	if strings.Contains(none.String(), ":nth-child(") {
		t.Errorf("未开文本动画却产出了分段规则:\n%s", none.String())
	}
}

func TestHeadingCSSTextAnimDelay(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "标题", TextAnim: "words", TextAnimDelay: 80}, &b)
	out := b.String()
	for _, want := range []string{"animation-delay: 0ms", "animation-delay: 80ms", "animation-delay: 1600ms"} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
}

func TestHeadingCSSHighlightSuppressesAnim(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "标题", TextAnim: "chars", HighlightColor: "#ff0"}, &b)
	out := b.String()
	if strings.Contains(out, ":nth-child(") {
		t.Errorf("高亮盒与拆分动画不该叠加:\n%s", out)
	}
	if !strings.Contains(out, ".sky-c-t .sky-heading-highlight {\n  background: #ff0;") {
		t.Errorf("缺少高亮盒规则:\n%s", out)
	}
}

func TestHeadingCSSTextWrapAlways(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "标题"}, &b)
	if !strings.Contains(b.String(), "text-wrap: balance") {
		t.Errorf("缺少 text-wrap: balance:\n%s", b.String())
	}
}

// 副标题与主标题的间距必须走网格行间距，不能写成副标题的 margin。
//
// 副标题是 grid item，外边距推不开相邻网格项 —— 之前写 margin-bottom 时
// 「副标题与主标题间距」这个字段在九宫格模式下完全没有效果。
func TestHeadingCSSSubtitleSpacingUsesRowGap(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "标题", Subtitle: "副题", SubtitleSpacing: "18px"}, &b)
	out := b.String()
	if !strings.Contains(out, "row-gap: 18px") {
		t.Errorf("间距应落在容器 row-gap 上:\n%s", out)
	}
	if strings.Contains(out, "margin-bottom: 18px") {
		t.Errorf("间距不能写成副标题的 margin-bottom（grid item 上无效）:\n%s", out)
	}
}
