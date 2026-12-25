package cardstack

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestFlipbookFormulaCSS(t *testing.T) {
	p := &Props{Trigger: TriggerHover, Shape: ShapeFlipbook, Count: 5}
	s := compiled(t, nodeOf(p, 0), p)

	for _, want := range []string{
		"perspective: 1100px;",
		"transform-style: preserve-3d;",
		"transform-origin: left center;",
		"backface-visibility: hidden;",
		"z-index: 5;",
		"z-index: 1;",
		"rotateY(-42.00deg)",
		"rotateY(-29.40deg)",
		"rotateY(-20.58deg)",
		"rotateY(-14.41deg)",
		"rotateY(-10.08deg)",
		"transition-delay: 0ms;",
		"transition-delay: 28ms;",
		"transition-delay: 56ms;",
		"transition-delay: 84ms;",
		"transition-delay: 112ms;",
		"transition-duration: 520ms;",
		"--sky-cs-ease: var(--sky-ease-out, cubic-bezier(0.22, 1, 0.36, 1));",
		"transition-timing-function: var(--sky-cs-ease);",
		":focus-within",
		".is-unfolded",
		"::after",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("叠页翻书模式缺少 %q", want)
		}
	}

	// 验证倒序收回：第 1 张（封面）基础态延迟为 112ms，第 5 张（最内层）基础态延迟为 0ms。
	firstCard := sliceRule(s, ".sky-c-n1 .sky-cardstack-track .sky-cardstack-card:nth-child(1) {")
	lastCard := sliceRule(s, ".sky-c-n1 .sky-cardstack-track .sky-cardstack-card:nth-child(5) {")
	if !strings.Contains(firstCard, "transition-delay: 112ms;") {
		t.Errorf("封面合上延迟应为 112ms（最后收回），实际：%s", firstCard)
	}
	if !strings.Contains(lastCard, "transition-delay: 0ms;") {
		t.Errorf("最内层合上延迟应为 0ms（最先收回），实际：%s", lastCard)
	}

	// 悬停时不出现单卡跳出放大，避免破坏左侧书脊对齐。
	for _, notWant := range []string{"translate: 0 -20px", "scale: 1.1", "filter: hue-rotate("} {
		if strings.Contains(s, notWant) {
			t.Errorf("叠页翻书不应产出 %q", notWant)
		}
	}
}

func TestFlipbookCustomParams(t *testing.T) {
	p := &Props{
		Trigger:   TriggerHover,
		Shape:     ShapeFlipbook,
		Count:     3,
		FlipAngle: 60,
		FlipDecay: 50,
		FlipDelay: 40,
	}
	s := compiled(t, nodeOf(p, 0), p)
	for _, want := range []string{
		"rotateY(-60.00deg)",
		"rotateY(-30.00deg)",
		"rotateY(-15.00deg)",
		"transition-delay: 0ms;",
		"transition-delay: 40ms;",
		"transition-delay: 80ms;",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("自定义叠页参数缺少 %q", want)
		}
	}
}

func TestFlipbookStyles(t *testing.T) {
	cases := []struct {
		style string
		want  string
	}{
		{FlipStyleDefault, "rgba(15,23,42,.08) 0%, rgba(15,23,42,0) 14%"},
		{FlipStyleSkeuomorphic, "rgba(255,255,255,.22) 6%"},
		{FlipStyleMinimal, "rgba(15,23,42,.05) 0%, rgba(15,23,42,0) 10%"},
	}
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			p := &Props{Trigger: TriggerHover, Shape: ShapeFlipbook, FlipStyle: tc.style, Count: 4}
			s := compiled(t, nodeOf(p, 0), p)
			if !strings.Contains(s, tc.want) {
				t.Errorf("风格 %s 缺少特征 %q", tc.style, tc.want)
			}
		})
	}
}

func TestFlipbookViewFeature(t *testing.T) {
	p := &Props{Trigger: TriggerHover, Shape: ShapeFlipbook, Count: 5}
	node := nodeOf(p, 0)
	v, err := BuildView(node, p, &core.RenderContext{})
	if err != nil {
		t.Fatalf("BuildView 失败: %v", err)
	}
	if !v.Flipbook {
		t.Fatalf("BuildView 应将 Flipbook 置为 true")
	}
	attrs, _ := v.DeclareFeatures()
	found := false
	for _, a := range attrs {
		if a == "data-cardstack-flipbook" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("DeclareFeatures 缺少 data-cardstack-flipbook，实际: %v", attrs)
	}
	if !v.Zoom {
		t.Errorf("默认 zoom 应为 true")
	}
	pOff := &Props{Trigger: TriggerHover, Shape: ShapeFlipbook, FlipStyle: FlipStyleDefault, Zoom: "off", Count: 5}
	if err := (&Component{}).Validate(nodeOf(pOff, 0), map[string]bool{}); err != nil {
		t.Errorf("FlipStyleDefault(%q) 校验失败: %v", FlipStyleDefault, err)
	}
	vOff, err := BuildView(nodeOf(pOff, 0), pOff, &core.RenderContext{})
	if err != nil {
		t.Fatalf("BuildView(zoom=off) 失败: %v", err)
	}
	if vOff.Zoom {
		t.Errorf("Zoom=off 时 BuildView 应将 Zoom 置为 false")
	}
}

func TestFlipbookNotAffectOtherShapes(t *testing.T) {
	for _, shape := range []string{"", ShapeFan, ShapeLine, ShapeBook} {
		p := &Props{Trigger: TriggerHover, Shape: shape, Count: 3}
		s := compiled(t, nodeOf(p, 0), p)
		if strings.Contains(s, "--sky-flip-sheen-bg") || strings.Contains(s, "--sky-flip-spine-bg") {
			t.Errorf("形态 %q 不应产出叠页翻书变量", shape)
		}
	}
}

func TestTactileShapesCompileAndDeclareManual(t *testing.T) {
	cases := []struct {
		shape string
		want  string
	}{
		{ShapeFolder, "rotateX(-22deg)"},
		{ShapeSleeve, "translate3d(78px, -8px, 0) rotate(1.6deg)"},
		{ShapeAccordion, "rotateY(26deg)"},
		{ShapeExpand, "flex-grow: 4.5"},
	}
	for _, tc := range cases {
		t.Run(tc.shape, func(t *testing.T) {
			p := &Props{Trigger: TriggerHover, Shape: tc.shape, Count: 4}
			node := nodeOf(p, 0)
			s := compiled(t, node, p)
			if !strings.Contains(s, tc.want) {
				t.Errorf("形态 %s 缺少 %q", tc.shape, tc.want)
			}
			for _, notWant := range []string{"translate: 0 -20px", "scale: 1.1"} {
				if strings.Contains(s, notWant) {
					t.Errorf("形态 %s 不应产出 %q", tc.shape, notWant)
				}
			}
			v, err := BuildView(node, p, &core.RenderContext{})
			if err != nil {
				t.Fatalf("BuildView 失败: %v", err)
			}
			if !v.HoverManual {
				t.Errorf("形态 %s 应置 HoverManual=true", tc.shape)
			}
		})
	}
}

func sliceRule(css, marker string) string {
	i := strings.Index(css, marker)
	if i < 0 {
		return ""
	}
	rest := css[i:]
	end := strings.Index(rest, "}")
	if end < 0 {
		return rest
	}
	return rest[:end+1]
}
