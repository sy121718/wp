package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestCompileInteractionAnimationTracks(t *testing.T) {
	// 三条关键帧：淡入 + 位移 + 模糊，编译产物须含对应的 @keyframes 与 animation 简写。
	p := InteractionProps{AnimationTracks: []AnimationTrack{
		{
			Name:       "fade",
			DurationMs: 1200,
			Easing:     "ease-out",
			Frames: []AnimationFrame{
				{Offset: 0, Opacity: "0"},
				{Offset: 100, Opacity: "1"},
			},
		},
		{
			Name:       "shift",
			DurationMs: 800,
			Easing:     "linear",
			Frames: []AnimationFrame{
				{Offset: 0, Transform: "translateX(-40px)"},
				{Offset: 100, Transform: "translateX(0px)"},
			},
		},
		{
			Name:       "blur",
			DurationMs: 600,
			Frames: []AnimationFrame{
				{Offset: 0, Filter: "blur(4px)"},
				{Offset: 100, Filter: "none"},
			},
		},
	}}
	if err := ValidateInteraction(p); err != nil {
		t.Fatalf("三条轨道校验失败: %v", err)
	}
	b := NewCSSBuckets()
	CompileInteraction(".sky-c-n1", p, b)
	out := b.String()

	if n := strings.Count(out, "@keyframes sky-track-"); n != 3 {
		t.Errorf("应有 3 条 @keyframes，实际 %d:\n%s", n, out)
	}
	for _, want := range []string{
		"opacity: 0", "opacity: 1",
		"transform: translateX(-40px)", "transform: translateX(0px)",
		"filter: blur(4px)", "filter: none",
		"animation: sky-track-",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q:\n%s", want, out)
		}
	}
}

func TestAnimationTracksMarqueePreset(t *testing.T) {
	p := InteractionProps{AnimationTracks: []AnimationTrack{{
		Name:       "marquee-a",
		Preset:     "marquee",
		DurationMs: 21240,
		Easing:     "linear",
		Iterations: "infinite",
		FromX:      "0",
		ToX:        "-100",
		StaggerMs:  500,
	}}}
	if err := ValidateInteraction(p); err != nil {
		t.Fatalf("跑马灯轨道校验失败: %v", err)
	}
	b := NewCSSBuckets()
	CompileInteraction(".sky-c-m", p, b)
	out := b.String()
	for _, want := range []string{
		"translateX(0%)", "translateX(-50%)", "translateX(-100%)",
		"animation: sky-track-", "21.24s", "infinite both",
		"animation-delay: calc(0s + min(var(--sky-stagger-cap, 86400s), var(--sky-item-index, var(--sky-track-index, 0)) * 0.5s))",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q:\n%s", want, out)
		}
	}
}

func TestAnimationTracksScrollTrigger(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scroll AnimationScroll
		want   []string
	}{
		{
			name:   "滚动一次",
			scroll: AnimationScroll{Trigger: "hero", Once: true},
			want:   []string{"animation-timeline: view()", "animation-range: entry 0% entry 100%"},
		},
		{
			name:   "滚动擦洗",
			scroll: AnimationScroll{Trigger: "hero", Scrub: true, Start: "top 80%", End: "bottom 20%"},
			want:   []string{"animation-timeline: view()", "animation-range: top 80% bottom 20%"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := InteractionProps{AnimationTracks: []AnimationTrack{{
				Name:       "scroll-rise",
				DurationMs: 500,
				Frames: []AnimationFrame{
					{Offset: 0, Transform: "translateY(40px)", Opacity: "0"},
					{Offset: 100, Transform: "translateY(0px)", Opacity: "1"},
				},
				Scroll: &tc.scroll,
			}}}
			if err := ValidateInteraction(p); err != nil {
				t.Fatalf("滚动轨道校验失败: %v", err)
			}
			b := NewCSSBuckets()
			CompileInteraction(".sky-c-s", p, b)
			out := b.String()
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("产物缺少 %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestAnimationTracksRejectUnsafeValues(t *testing.T) {
	// 危险值必须在校验期被拒，不能借轨道通道进入 CSS 产物。
	cases := []struct {
		name  string
		track AnimationTrack
	}{
		{"transform 注入声明", AnimationTrack{Name: "x", Frames: []AnimationFrame{{Offset: 0, Transform: "translateX(1px); color: red"}}}},
		{"transform 用 url", AnimationTrack{Name: "x", Frames: []AnimationFrame{{Offset: 0, Transform: "translateX(url(javascript:alert(1)))"}}}},
		{"filter 脚本协议", AnimationTrack{Name: "x", Frames: []AnimationFrame{{Offset: 0, Filter: "url(javascript:alert(1))"}}}},
		{"opacity 越界", AnimationTrack{Name: "x", Frames: []AnimationFrame{{Offset: 0, Opacity: "2"}}}},
		{"offset 越界", AnimationTrack{Name: "x", Frames: []AnimationFrame{{Offset: 101, Opacity: "1"}}}},
		{"轨道名注入", AnimationTrack{Name: "x{}body{display:none", Frames: []AnimationFrame{{Offset: 0, Opacity: "1"}}}},
		{"滚动区间注入", AnimationTrack{Name: "x", Scroll: &AnimationScroll{Start: "top 10%; } body{display:none"}, Frames: []AnimationFrame{{Offset: 0, Opacity: "1"}}}},
		{"未知预设", AnimationTrack{Name: "x", Preset: "gsap-arbitrary", Frames: []AnimationFrame{{Offset: 0, Opacity: "1"}}}},
		{"跑马灯非法坐标", AnimationTrack{Name: "x", Preset: "marquee", FromX: "javascript:alert(1)", ToX: "10"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateInteraction(InteractionProps{AnimationTracks: []AnimationTrack{tc.track}}); err == nil {
				t.Errorf("危险值 %+v 应当被拒", tc.track)
			}
		})
	}
}

func TestAnimationTracksDeterministic(t *testing.T) {
	// 确定性构建：同一 props 两次编译产生相同字节，关键帧名不依赖随机源。
	p := InteractionProps{AnimationTracks: []AnimationTrack{{
		Name:       "pulse",
		DurationMs: 1000,
		Frames: []AnimationFrame{
			{Offset: 0, Transform: "scale(1)", Opacity: "1"},
			{Offset: 50, Transform: "scale(1.1)", Opacity: "0.5"},
			{Offset: 100, Transform: "scale(1)", Opacity: "1"},
		},
	}}}
	compile := func() string {
		b := NewCSSBuckets()
		CompileInteraction(".sky-c-d", p, b)
		return b.String()
	}
	first := compile()
	if n := strings.Count(first, "@keyframes sky-track-"); n != 1 {
		t.Fatalf("应有 1 条关键帧，实际 %d:\n%s", n, first)
	}
	if second := compile(); first != second {
		t.Errorf("两次编译产物不一致:\n%s\n---\n%s", first, second)
	}
}

func TestStageAndCardMotion(t *testing.T) {
	b := &CSSBuckets{}
	for _, p := range []InteractionProps{{HoverEffect: "card-glow"}, {ScrollStory: "stage"}, {AnimationTracks: []AnimationTrack{{Name: "body", Frames: []AnimationFrame{{Offset: 0, Opacity: "0"}, {Offset: 100, Opacity: "1"}}, Scroll: &AnimationScroll{Trigger: "section", Scrub: true}}}}} {
		if err := ValidateInteraction(p); err != nil {
			t.Fatal(err)
		}
		CompileInteraction(".sample", p, b)
	}
	for _, want := range []string{"@media (hover: hover) and (prefers-reduced-motion: no-preference)", "view-timeline-name: --sky-section", "animation-timeline: --sky-section", "contain 0% contain 100%", ":focus-within", ":has(:focus-visible)", "scale(1.05)", "radial-gradient"} {
		if !strings.Contains(b.String(), want) {
			t.Fatalf("缺 %s\n%s", want, b.String())
		}
	}
}

func TestMixedStageTracksRetainIndependentMotion(t *testing.T) {
	p := InteractionProps{AnimationTracks: []AnimationTrack{
		{Name: "spin", Preset: "rotate", Easing: "ease-out"},
		{Name: "depth", Preset: "pulse", Scroll: &AnimationScroll{Trigger: "section", Scrub: true}},
	}}
	if err := ValidateInteraction(p); err != nil {
		t.Fatal(err)
	}
	b := &CSSBuckets{}
	CompileInteraction(".mixed", p, b)
	css := b.String()
	if strings.Count(css, "animation: sky-track-") != 2 || strings.Count(css, "--sky-section") != 1 || !strings.Contains(css, "ease-out") {
		t.Fatal(css)
	}
	p.AnimationTracks = nil
	for i := 0; i < 21; i++ {
		p.AnimationTracks = append(p.AnimationTracks, AnimationTrack{Name: fmt.Sprintf("track%d", i), Preset: "rotate"})
	}
	if ValidateInteraction(p) == nil {
		t.Fatal("隐式展开的帧必须计入总预算")
	}
}

func TestAnimationTrackFillAndResponsiveStage(t *testing.T) {
	custom := AnimationTrack{Name: "fade", Frames: []AnimationFrame{{Opacity: "1"}, {Offset: 100, Opacity: "0.3"}}}
	if trackFill(custom) != "both" {
		t.Fatal("丢失作者自定义终态")
	}
	custom.Frames[1].Opacity = "1"
	if trackFill(custom) != "backwards" {
		t.Fatal("入场结束后仍占用组件的悬停属性")
	}
	p := InteractionProps{AnimationTracks: []AnimationTrack{
		custom,
		{Name: "fg", Preset: "stagger", Device: BreakpointMobile, Scroll: &AnimationScroll{Trigger: "section", Scrub: true}},
	}}
	b := NewCSSBuckets()
	CompileInteraction(".layer", p, b)
	css := b.String()
	if !strings.Contains(css, "@media (max-width: 767px) {\n@supports (animation-timeline: view()) {\n"+stageActive) ||
		strings.Count(css, "--sky-section") != 1 || !strings.Contains(css, "animation-timeline: auto, --sky-section") {
		t.Fatalf("移动端舞台边界或独立轨道丢失\n%s", css)
	}
}
