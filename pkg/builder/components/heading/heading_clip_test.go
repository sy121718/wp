package heading

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestHeadingClipReveal(t *testing.T) {
	p := &Props{Text: "品牌新篇章", Tag: "h1", ClipReveal: true}
	b := &core.CSSBuckets{}
	CompileCSS("h1", p, b)
	css := b.String()
	for _, want := range []string{
		"@keyframes sky-h-clip-in",
		"clip-path: inset(100% 0 0 0)",
		"animation-timeline: view()",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("标题遮罩揭开 CSS 缺少 %q", want)
		}
	}
	p2 := &Props{Text: "逐字揭开", Tag: "h2", TextAnim: "chars", TextAnimEffect: "clip"}
	b2 := &core.CSSBuckets{}
	CompileCSS("h2", p2, b2)
	if !strings.Contains(b2.String(), "animation: sky-h-clip-in") {
		t.Errorf("分段文字动效 clip 应引用 sky-h-clip-in")
	}
}
