package core

import (
	"strings"
	"testing"
)

// declOf 取出 sel 规则块里某个属性的完整值（分号前的原文）。
//
// 动效的四个列表属性必须逐项对齐：animation / animation-timing-function /
// animation-timeline / animation-range 都是列表属性，给的值少于 animation-name 条数时
// 浏览器会把最后一个值重复到所有动画上。断言用完整字符串比对，不用 Contains ——
// "view()" 是 "view(), auto" 的前缀，Contains 抓不到漏写的 auto。
func declOf(t *testing.T, css, sel, prop string) (string, bool) {
	t.Helper()
	inBlock := false
	for _, raw := range strings.Split(css, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasSuffix(line, "{") {
			inBlock = strings.TrimSpace(strings.TrimSuffix(line, "{")) == sel
			continue
		}
		if !inBlock {
			continue
		}
		if line == "}" {
			return "", false
		}
		if strings.HasPrefix(line, prop+": ") {
			return strings.TrimSuffix(strings.TrimPrefix(line, prop+": "), ";"), true
		}
	}
	return "", false
}

func mustDecl(t *testing.T, css, sel, prop, want string) {
	t.Helper()
	got, ok := declOf(t, css, sel, prop)
	if !ok {
		t.Fatalf("缺少 %s 声明（%s）\n%s", prop, sel, css)
	}
	if got != want {
		t.Errorf("%s 不符\n期望: %q\n实际: %q\n%s", prop, want, got, css)
	}
}

func mustNoDecl(t *testing.T, css, sel, prop string) {
	t.Helper()
	if got, ok := declOf(t, css, sel, prop); ok {
		t.Errorf("%s 不该出现（实际 %q）\n%s", prop, got, css)
	}
}

// 入场 + 滚动显现 + 循环三者并存：这是用户实际踩到的组合。
// 循环动画若不给时间线，浏览器会把入场动画的 view() 重复给它 —— infinite 失效，
// 元素静止时循环动画停在第 0 帧，表现就是「动效没生效」。
func TestAnimationListsAlignWithThreeEffects(t *testing.T) {
	b := &CSSBuckets{}
	CompileInteraction(".t", InteractionProps{
		Entrance:     "fade-in-up",
		ScrollReveal: "reveal",
		LoopEffect:   "float",
	}, b)
	css := b.String()

	mustDecl(t, css, ".t", "animation",
		"sky-fade-in-up 0.6s ease backwards, sky-loop-float 2.4s ease-in-out infinite")
	mustDecl(t, css, ".t", "animation-timing-function", SpringStandardCurve+", ease-in-out")
	mustDecl(t, css, ".t", "animation-timeline", "view(), auto")
	mustDecl(t, css, ".t", "animation-range", "entry 0% entry 60%, normal")

	for _, kf := range []string{"@keyframes sky-fade-in-up", "@keyframes sky-loop-float"} {
		if !strings.Contains(css, kf) {
			t.Errorf("缺少关键帧 %s\n%s", kf, css)
		}
	}
}

// 缓动覆盖也要逐项：弹簧曲线只替入场动画那一项，循环动画保留自己的 ease-in-out。
func TestAnimationListsAlignWithEasingOverride(t *testing.T) {
	for _, tc := range []struct{ easing, curve string }{
		{"soft", SpringSoftCurve},
		{"bouncy", SpringBouncyCurve},
		{"circ-out", EaseOutCirc},
		{"back-out", EaseOutBack},
	} {
		t.Run(tc.easing, func(t *testing.T) {
			b := &CSSBuckets{}
			CompileInteraction(".t", InteractionProps{
				Entrance:       "zoom-in",
				EntranceEasing: tc.easing,
				ScrollReveal:   "reveal",
				LoopEffect:     "pulse",
			}, b)
			css := b.String()
			mustDecl(t, css, ".t", "animation-timing-function", tc.curve+", ease-in-out")
			mustDecl(t, css, ".t", "animation-timeline", "view(), auto")
			mustDecl(t, css, ".t", "animation-range", "entry 0% entry 60%, normal")
		})
	}
}

// 只有循环动画时不得出现任何滚动时间线声明。
func TestAnimationListsLoopOnlyHasNoTimeline(t *testing.T) {
	b := &CSSBuckets{}
	CompileInteraction(".t", InteractionProps{LoopEffect: "float"}, b)
	css := b.String()

	mustDecl(t, css, ".t", "animation", "sky-loop-float 2.4s ease-in-out infinite")
	mustNoDecl(t, css, ".t", "animation-timeline")
	mustNoDecl(t, css, ".t", "animation-range")
	mustNoDecl(t, css, ".t", "animation-timing-function")
}

// 只有入场动画时，时间线/范围都只给一项，不得多出 auto / normal。
func TestAnimationListsEntranceOnlyHasSingleTimelineItem(t *testing.T) {
	b := &CSSBuckets{}
	CompileInteraction(".t", InteractionProps{Entrance: "fade-in-up", ScrollReveal: "reveal"}, b)
	css := b.String()

	mustDecl(t, css, ".t", "animation", "sky-fade-in-up 0.6s ease backwards")
	mustDecl(t, css, ".t", "animation-timeline", "view()")
	mustDecl(t, css, ".t", "animation-range", "entry 0% entry 60%")
	mustDecl(t, css, ".t", "animation-timing-function", SpringStandardCurve)
}

// 入场动画但没开滚动显现：不给时间线，动画按文档时间线在加载时播一次。
func TestAnimationListsEntranceWithoutRevealHasNoTimeline(t *testing.T) {
	b := &CSSBuckets{}
	CompileInteraction(".t", InteractionProps{Entrance: "fade-in-up"}, b)
	css := b.String()

	mustNoDecl(t, css, ".t", "animation-timeline")
	mustNoDecl(t, css, ".t", "animation-range")
}

// 经典缓动：简写里的 ease 就是最终值，不需要再输出 timing-function 列表。
func TestAnimationListsClassicEasingEmitsNoTimingList(t *testing.T) {
	b := &CSSBuckets{}
	CompileInteraction(".t", InteractionProps{
		Entrance:       "fade-in-up",
		EntranceEasing: "classic",
		ScrollReveal:   "reveal",
		LoopEffect:     "float",
	}, b)
	css := b.String()

	mustNoDecl(t, css, ".t", "animation-timing-function")
	mustDecl(t, css, ".t", "animation-timeline", "view(), auto")
	mustDecl(t, css, ".t", "animation-range", "entry 0% entry 60%, normal")
}

// 滚动叙事：单条动画，保持 view() + entry..exit，且循环/入场项不会混进来。
func TestAnimationListsScrollStorySingleItem(t *testing.T) {
	for _, word := range []string{"zoom", "rise", "fade"} {
		t.Run(word, func(t *testing.T) {
			b := &CSSBuckets{}
			CompileInteraction(".t", InteractionProps{ScrollStory: word}, b)
			css := b.String()
			mustDecl(t, css, ".t", "animation", "sky-story-"+word+" linear both")
			mustDecl(t, css, ".t", "animation-timeline", "view()")
			mustDecl(t, css, ".t", "animation-range", "entry 0% exit 100%")
			mustNoDecl(t, css, ".t", "animation-timing-function")
		})
	}
}

// 入场延迟要落在简写里，且不影响四个列表的对齐。
func TestAnimationListsEntranceDelayKeepsAlignment(t *testing.T) {
	b := &CSSBuckets{}
	CompileInteraction(".t", InteractionProps{
		Entrance:       "fade-in-up",
		EntranceDelay:  0.3,
		EntranceEasing: "classic",
		ScrollReveal:   "reveal",
		LoopEffect:     "float",
	}, b)
	css := b.String()
	mustDecl(t, css, ".t", "animation",
		"sky-fade-in-up 0.6s ease 0.3s backwards, sky-loop-float 2.4s ease-in-out infinite")
	mustDecl(t, css, ".t", "animation-timeline", "view(), auto")
	mustDecl(t, css, ".t", "animation-range", "entry 0% entry 60%, normal")
}
