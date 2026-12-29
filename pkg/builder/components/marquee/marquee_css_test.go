package marquee

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestMarqueeCSSPerInstanceKeyframes(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("abc", &Props{Speed: 6}, &b)
	out := b.String()
	if !strings.Contains(out, "@keyframes sky-marquee-abc {") {
		t.Errorf("帧名应带实例 id:\n%s", out)
	}
	if !strings.Contains(out, "animation: sky-marquee-abc 6s linear infinite;") {
		t.Errorf("动画引用与帧名不一致:\n%s", out)
	}
	if strings.Contains(out, "{{") {
		t.Errorf("产物里残留占位:\n%s", out)
	}
}

func TestMarqueeCSSDirection(t *testing.T) {
	// 轨道里只装一份内容（第二份是并列的另一条轨道），所以位移必须是一整份内容宽度。
	// 百分比按元素自身宽解析：-50% 只走半份内容，循环点会在接缝处跳半个屏幕。
	var left core.CSSBuckets
	compileCSS("t", &Props{}, &left)
	leftOut := left.String()
	if !strings.Contains(leftOut, "from { transform: translateX(0) }") {
		t.Errorf("默认向左：起点应为 0:\n%s", leftOut)
	}
	if !strings.Contains(leftOut, "to { transform: translateX(-100%) }") {
		t.Errorf("默认向左：终点应为一整份内容宽度:\n%s", leftOut)
	}
	if strings.Contains(leftOut, "translateX(-50%)") {
		t.Errorf("默认向左：位移不能停在半个内容宽度（接缝会跳变）:\n%s", leftOut)
	}

	var right core.CSSBuckets
	compileCSS("t", &Props{Direction: DirRight}, &right)
	out := right.String()
	if !strings.Contains(out, "from { transform: translateX(-100%) }") || !strings.Contains(out, "to { transform: translateX(0) }") {
		t.Errorf("向右：起止值应对调为一整份内容宽度:\n%s", out)
	}
}

func TestMarqueeCSSOptionalRules(t *testing.T) {
	var plain core.CSSBuckets
	compileCSS("t", &Props{}, &plain)
	out := plain.String()
	if strings.Contains(out, "animation-play-state") {
		t.Errorf("未开悬停暂停时不该产出该规则:\n%s", out)
	}
	base, reduced, ok := strings.Cut(out, "@media (prefers-reduced-motion: reduce)")
	if !ok || !strings.Contains(reduced, "overflow-x: auto") || !strings.Contains(reduced, "animation: none") ||
		!strings.Contains(reduced, ".sky-marquee-track[inert] {\n  display: none;") {
		t.Fatalf("减少动态时应保留可滚动的原件、隐藏副本并停止循环:\n%s", out)
	}
	if strings.Count(base, ".sky-c-t {") != 1 || strings.Contains(out, "background:") {
		t.Errorf("未设背景时不该多出一条容器规则:\n%s", out)
	}
	if strings.Contains(out, "padding-top") {
		t.Errorf("未设内边距时不该产出该规则:\n%s", out)
	}

	if !strings.Contains(out, "gap: 24px;") || !strings.Contains(out, "padding-right: 24px;") {
		t.Errorf("间距未兜底 24px:\n%s", out)
	}

	var full core.CSSBuckets
	compileCSS("t", &Props{PauseOnHover: true, Background: "#eee", Padding: "8px", Gap: "32px"}, &full)
	fullOut := full.String()
	for _, want := range []string{
		"animation-play-state: paused;",
		"background: #eee;",
		"padding-top: 8px;",
		"padding-bottom: 8px;",
		"gap: 32px;",
		"padding-right: 32px;",
	} {
		if !strings.Contains(fullOut, want) {
			t.Errorf("产物缺少 %q\n%s", want, fullOut)
		}
	}

	if !strings.Contains(out, "width: 100%;") || !strings.Contains(out, "max-width: 100%;") || !strings.Contains(out, "min-width: 0;") {
		t.Errorf("跑马灯根节点缺少防溢出宽度边界:\n%s", out)
	}

	var sized core.CSSBuckets
	compileCSS("s", &Props{ItemWidth: "200px", ItemHeight: "88px"}, &sized)
	sizedOut := sized.String()
	for _, want := range []string{"width: min(100vw, 200px);", "height: 88px;"} {
		if !strings.Contains(sizedOut, want) {
			t.Errorf("单项固定尺寸规则缺少 %q:\n%s", want, sizedOut)
		}
	}
}
