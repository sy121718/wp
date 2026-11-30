package core

import (
	"strings"
	"testing"
)

// TestAnimationTracksNeverEmitDangerousCSS 钉住轨道通道与组件 CSS 共用同一道闸门：
// @import、脚本协议、可执行属性都不能从轨道值或滚动配置里进入产物。
func TestAnimationTracksNeverEmitDangerousCSS(t *testing.T) {
	dangerous := []string{
		"@import url(https://evil.example/x.css)",
		"javascript:alert(1)",
		"url(javascript:alert(1))",
		"expression(alert(1))",
		"; } body { display: none",
	}
	for _, bad := range dangerous {
		t.Run(bad, func(t *testing.T) {
			tracks := []AnimationTrack{
				{Name: "x", Frames: []AnimationFrame{{Offset: 0, Filter: bad}}},
				{Name: "y", Frames: []AnimationFrame{{Offset: 0, Transform: bad}}},
				{Name: "z", Scroll: &AnimationScroll{Start: bad}, Frames: []AnimationFrame{{Offset: 0, Opacity: "1"}}},
			}
			for _, tr := range tracks {
				if err := ValidateInteraction(InteractionProps{AnimationTracks: []AnimationTrack{tr}}); err == nil {
					t.Errorf("危险值 %q 未被校验期拒绝", bad)
				}
			}
		})
	}
	// 白名单属性本身也必须拒绝脚本协议值，防止绕过轨道直接写组件 CSS。
	for _, d := range []string{
		"animation: @import url(https://evil.example/x.css)",
		"filter: url(javascript:alert(1))",
		"animation-timeline: javascript:alert(1)",
	} {
		if err := validateCSSDecl(d); err == nil {
			t.Errorf("白名单声明 %q 应当被拒", d)
		}
	}
}

// TestAnimationTrackWhitelistedProps 确认轨道用到的属性都在 CSS 白名单里：
// 少了任意一个都会让产物声明被静默丢弃。
func TestAnimationTrackWhitelistedProps(t *testing.T) {
	for _, prop := range []string{
		"animation", "animation-delay", "animation-timing-function",
		"animation-timeline", "animation-range", "transform", "opacity", "filter",
	} {
		if !isSafeDeclProp(prop) {
			t.Errorf("轨道属性 %q 不在 CSS 白名单", prop)
		}
	}
	// 危险可执行属性永远不能被白名单放行。
	for _, prop := range []string{"behavior", "-moz-binding", "expression"} {
		if isSafeDeclProp(prop) {
			t.Errorf("危险属性 %q 不应在白名单", prop)
		}
	}
}

// TestAnimationTrackNoScriptOutput 端到端确认产物不含 <script>、@import、脚本协议。
func TestAnimationTrackNoScriptOutput(t *testing.T) {
	p := InteractionProps{AnimationTracks: []AnimationTrack{{
		Name:       "safe",
		DurationMs: 1000,
		Frames: []AnimationFrame{
			{Offset: 0, Opacity: "0", Filter: "blur(3px)"},
			{Offset: 100, Opacity: "1", Filter: "none"},
		},
	}}}
	b := NewCSSBuckets()
	CompileInteraction(".t", p, b)
	out := strings.ToLower(b.String())
	for _, bad := range []string{"@import", "javascript:", "<script", "expression("} {
		if strings.Contains(out, bad) {
			t.Errorf("产物含危险内容 %q:\n%s", bad, b.String())
		}
	}
}
