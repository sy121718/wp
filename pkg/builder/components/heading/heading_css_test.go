package heading

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 节点可变的副标题样式必须限定在该节点内，避免同页不同配置相互污染。
func TestHeadingCSSSubtitleRulesEmitted(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Text: "标题", Subtitle: "副题", SubtitleColor: "#ff0000", SubtitleFontSize: "14px"}, &b)
	out := b.String()
	for _, want := range []string{
		".sky-c-t.sky-heading-wrap {",
		".sky-c-t .sky-heading-sub {",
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
		if !strings.Contains(out, ".sky-c-t .sky-heading-main.sky-h-"+pos+" {") {
			t.Errorf("主标题位置选择器必须命中子元素 %q:\n%s", pos, out)
		}
		if strings.Contains(out, ".sky-c-t.sky-h-"+pos+" {") {
			t.Errorf("主标题位置类未挂在根节点 %q", pos)
		}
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
	for _, want := range []string{"text-wrap: balance", "overflow-wrap: anywhere", "min-width: 0", "grid-template-columns: repeat(3, minmax(0, 1fr))"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("长词完整断行缺少 %q:\n%s", want, b.String())
		}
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
