package core

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type TextStyle struct {
	Desktop TextStyleValue `json:"desktop,omitempty"`
	Tablet  TextStyleValue `json:"tablet,omitempty"`
	Mobile  TextStyleValue `json:"mobile,omitempty"`
}

type TextStyleValue struct {
	FontSize string `json:"fontSize,omitempty"`

	LineHeight string `json:"lineHeight,omitempty"`

	TextAlign string `json:"textAlign,omitempty"`
}

var (
	typographyLenRe    = regexp.MustCompile(`^[0-9.]+(px|rem|em|vw|%)?$`)
	typographyClampRe  = regexp.MustCompile(`^clamp\([0-9.]+(px|rem|em|vw),\s*[0-9.]+(px|rem|em|vw),\s*[0-9.]+(px|rem|em|vw)\)$`)
	typographyAlignMap = map[string]bool{"left": true, "center": true, "right": true, "justify": true}
)

func ValidateTextStyle(nodeID string, ts *TextStyle) (err error) {
	for bp, v := range map[string]TextStyleValue{
		"desktop": ts.Desktop, "tablet": ts.Tablet, "mobile": ts.Mobile,
	} {
		if v.FontSize != "" && !isTypographyValue(v.FontSize) {
			return fmt.Errorf("节点 %s: 无效的 %s 端字号: %q", nodeID, bp, v.FontSize)
		}
		if v.LineHeight != "" && !isTypographyValue(v.LineHeight) {
			return fmt.Errorf("节点 %s: 无效的 %s 端行高: %q", nodeID, bp, v.LineHeight)
		}
		if v.TextAlign != "" && !typographyAlignMap[v.TextAlign] {
			return fmt.Errorf("节点 %s: 无效的 %s 端对齐: %q", nodeID, bp, v.TextAlign)
		}
	}
	return nil
}

func isTypographyValue(v string) bool {
	return len(v) <= 40 && (typographyLenRe.MatchString(v) || typographyClampRe.MatchString(v))
}

func (v TextStyleValue) Decls() []string {
	var decls []string
	if v.FontSize != "" {
		decls = append(decls, "font-size: "+v.FontSize)
	}
	if v.LineHeight != "" {
		decls = append(decls, "line-height: "+v.LineHeight)
	}
	if v.TextAlign != "" {
		decls = append(decls, "text-align: "+v.TextAlign)
	}
	return decls
}

func (ts TextStyle) BreakpointDecls(bp string) []string {
	switch bp {
	case BreakpointDesktop:
		return ts.Desktop.Decls()
	case BreakpointTablet:
		return ts.Tablet.Decls()
	case BreakpointMobile:
		return ts.Mobile.Decls()
	}
	return nil
}

type InteractionProps struct {
	Entrance string `json:"entrance,omitempty"`

	EntranceDelay float64 `json:"entranceDelay,omitempty"`

	EntranceDuration string `json:"entranceDuration,omitempty"`

	EntranceEasing string `json:"entranceEasing,omitempty"`

	ScrollReveal string `json:"scrollReveal,omitempty"`

	HoverEffect string `json:"hoverEffect,omitempty"`

	LoopEffect string `json:"loopEffect,omitempty"`

	ScrollStory string `json:"scrollStory,omitempty"`

	ActiveEffect string `json:"activeEffect,omitempty" ct:"select,=无,press=按下缩小,sink=按下下沉,pop=按下放大,glow=按下发光,sec=motion,label=按压反馈"`

	HoverLift bool `json:"hoverLift,omitempty"`

	Sticky bool `json:"sticky,omitempty"`

	StickyTop string `json:"stickyTop,omitempty"`
}

var (
	allowedEntrance = map[string]bool{
		"": true, "fade-in": true, "fade-in-up": true, "fade-in-down": true,
		"fade-in-left": true, "fade-in-right": true,
		"zoom-in": true, "zoom-in-out": true,
		"slide-in-up": true, "slide-in-down": true, "slide-in-left": true, "slide-in-right": true,
		"blur-in": true, "bounce-in": true, "rotate-in": true,

		"back-in-up": true, "back-in-down": true, "back-in-left": true, "back-in-right": true,
		"bounce-in-down": true, "bounce-in-up": true, "bounce-in-left": true, "bounce-in-right": true,
		"fade-in-top-left": true, "fade-in-top-right": true,
		"fade-in-bottom-left": true, "fade-in-bottom-right": true,
		"light-speed-in-left": true, "light-speed-in-right": true,
		"roll-in": true, "jack-in-the-box": true,
		"zoom-in-down": true, "zoom-in-up": true, "zoom-in-left": true, "zoom-in-right": true,
		"rotate-in-down-left": true, "rotate-in-down-right": true,
		"rotate-in-up-left": true, "rotate-in-up-right": true,
		"flip-in-x": true, "flip-in-y": true,

		// 以下四个来自 Motion Prompt #2-003（遮罩揭示）、#2-001（弹性弹入）、
		// #2-007（预备动作）、#2-095（故障干扰）的运动规格，按本仓的写法重写：
		// 只动 transform / opacity / clip-path，不引额外运行时。
		"mask-in": true, "pop-in": true, "anticipate-in": true, "glitch-in": true,
	}
	allowedEntranceDuration = map[string]bool{"": true, "fast": true, "normal": true, "slow": true}

	allowedEntranceEasing = map[string]bool{
		"": true,

		"spring": true, "soft": true, "bouncy": true,

		"classic":  true,
		"circ-out": true, "circ-in-out": true, "back-out": true, "quint-in-out": true,
	}
	allowedScrollReveal = map[string]bool{"": true, "reveal": true}
	allowedScrollStory  = map[string]bool{"": true, "zoom": true, "rise": true, "fade": true,
		// 视差：元素随滚动小幅度位移，来源 Motion Prompt #1-059。
		"parallax": true}
	allowedHoverEffect  = map[string]bool{"": true, "lift": true, "scale": true, "glow": true, "shadow": true, "underline": true, "shine": true,
		"sink": true, "grow": true, "border-glow": true, "text-glow": true, "skew": true,
		"img-zoom": true, "img-zoom-out": true, "img-gray": true, "img-blur": true, "img-bright": true, "img-sepia": true, "img-rotate": true, "img-flip": true,
		"img-hue": true,
		// 3D 倾斜（来源 Motion Prompt #1-124 的“指针处有透视差”思路，去掉光标跟随，
		// 只保留纯 CSS 的固定角度透视，保证无 JS、触屏可降级）。
		"tilt": true}
	allowedLoopEffect   = map[string]bool{"": true, "pulse": true, "float": true, "drift": true, "shake": true, "jello": true, "heartbeat": true, "blob": true, "flash": true, "rubber-band": true, "swing": true, "tada": true, "wobble": true, "head-shake": true, "bounce": true, "glow": true, "spin": true,
		// 来源 Motion Prompt #2-039（霓虹闪烁）、#2-006（挤压与拉伸）：只动 opacity / transform。
		"neon": true, "squash": true}
	allowedActiveEffect = map[string]bool{"": true, "press": true, "sink": true, "pop": true, "glow": true,
		// 按压扩散光环（来源 Motion Prompt #2-092 放射迸发的静态简化版）：
		// 只加一圈向外扩的 box-shadow，不需要粒子或额外 DOM。
		"ring": true}
)

// animEntry 是 animation 列表里的一项。
//
// animation / animation-timing-function / animation-timeline / animation-range 都是列表属性：
// 给的值少于 animation-name 条数时，浏览器把最后一个值重复应用到所有动画（CSS Animations
// Level 2）。所以给入场动画绑 view() 时必须同时为循环动画写 auto —— 否则循环动画也被钉在
// 滚动进度上，infinite 失效，元素静止时停在第 0 帧，作者看到的就是「动效没生效」。
type animEntry struct {
	shorthand string // animation 列表项，如 "sky-fade-in-up 0.6s ease backwards"
	easing    string // 简写里已写的 easing，作为 animation-timing-function 列表的默认值
	override  string // 覆盖简写 easing 时给的值（弹簧曲线 / 贝塞尔）
	timeline  string // "" = auto（不输出该项），非空 = 滚动时间线
	rangeVal  string // "" = normal
}

// animLists 按列表逐项对齐输出 animation 的四个属性。
// 某一项没设置时补该属性的默认值占位，绝不让浏览器去重复最后一个值。
func animLists(entries []animEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	shorthands := make([]string, 0, len(entries))
	timings := make([]string, 0, len(entries))
	timelines := make([]string, 0, len(entries))
	ranges := make([]string, 0, len(entries))
	anyOverride, anyTimeline, anyRange := false, false, false
	for _, e := range entries {
		shorthands = append(shorthands, e.shorthand)
		timings = append(timings, firstNonEmpty(e.override, e.easing))
		anyOverride = anyOverride || e.override != ""
		timelines = append(timelines, firstNonEmpty(e.timeline, "auto"))
		anyTimeline = anyTimeline || e.timeline != ""
		ranges = append(ranges, firstNonEmpty(e.rangeVal, "normal"))
		anyRange = anyRange || e.rangeVal != ""
	}
	out := []string{"animation: " + strings.Join(shorthands, ", ")}
	if anyOverride {
		out = append(out, "animation-timing-function: "+strings.Join(timings, ", "))
	}
	if anyTimeline {
		out = append(out, "animation-timeline: "+strings.Join(timelines, ", "))
	}
	if anyRange {
		out = append(out, "animation-range: "+strings.Join(ranges, ", "))
	}
	return out
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func entranceDurationCSS(d string) string {
	switch d {
	case "fast":
		return "0.3s"
	case "slow":
		return "1s"
	default:
		return "0.6s"
	}
}

type EffectKind string

const (
	KindEntrance EffectKind = "entrance"
	KindLoop     EffectKind = "loop"
	KindStory    EffectKind = "story"
)

var effectKindPrefix = map[EffectKind]string{
	KindEntrance: "sky-",
	KindLoop:     "sky-loop-",
	KindStory:    "sky-story-",
}

var effectNames = map[EffectKind]map[string]bool{
	KindEntrance: allowedEntrance,
	KindLoop:     allowedLoopEffect,
	KindStory:    allowedScrollStory,
}

func EffectKeyframeName(kind EffectKind, name string) string {
	if name == "" {
		return ""
	}
	return effectKindPrefix[kind] + name
}

func EffectAllowed(kind EffectKind, name string) bool {
	allowed, ok := effectNames[kind]
	if !ok {
		return false
	}
	return allowed[name]
}

var interactionFieldChecks = []func(p InteractionProps) string{
	func(p InteractionProps) string {
		if !EffectAllowed(KindEntrance, p.Entrance) {
			return fmt.Sprintf("无效的入场动效: %q", p.Entrance)
		}
		return ""
	},
	func(p InteractionProps) string {
		if p.EntranceDelay < 0 || p.EntranceDelay > 3 {
			return fmt.Sprintf("入场延迟 %.1fs 超限（0~3）", p.EntranceDelay)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !allowedEntranceDuration[p.EntranceDuration] {
			return fmt.Sprintf("无效的入场时长档位: %q（fast/normal/slow）", p.EntranceDuration)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !allowedEntranceEasing[p.EntranceEasing] {
			return fmt.Sprintf("无效的入场缓动: %q（spring/soft/bouncy/classic）", p.EntranceEasing)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !allowedScrollReveal[p.ScrollReveal] {
			return fmt.Sprintf("无效的滚动触发: %q", p.ScrollReveal)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !EffectAllowed(KindStory, p.ScrollStory) {
			return fmt.Sprintf("无效的滚动叙事: %q（zoom/rise/fade）", p.ScrollStory)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !allowedHoverEffect[p.HoverEffect] {
			return fmt.Sprintf("无效的悬浮效果: %q（lift/scale/glow/shadow/underline）", p.HoverEffect)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !allowedActiveEffect[p.ActiveEffect] {
			return fmt.Sprintf("无效的按压反馈: %q（press/sink/pop/glow）", p.ActiveEffect)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !EffectAllowed(KindLoop, p.LoopEffect) {
			return fmt.Sprintf("无效的循环动画: %q（pulse/float/glow/spin）", p.LoopEffect)
		}
		return ""
	},
	func(p InteractionProps) string {
		if p.StickyTop != "" && !IsSafeCSSValue(p.StickyTop) {
			return fmt.Sprintf("无效的吸顶偏移: %q", p.StickyTop)
		}
		return ""
	},
}

func ValidateInteraction(p InteractionProps) (err error) {
	for _, check := range interactionFieldChecks {
		if msg := check(p); msg != "" {
			return errors.New(msg)
		}
	}
	return validateInteractionRelations(p)
}

func validateInteractionRelations(p InteractionProps) (err error) {
	if p.ScrollStory == "" {
		return nil
	}
	switch {
	case p.Entrance != "":
		return errors.New("滚动叙事与入场动效互斥，请只选一种")
	case p.ScrollReveal != "":
		return errors.New("滚动叙事与滚动触发互斥，请只选一种")
	case p.LoopEffect != "":
		return errors.New("滚动叙事与循环动画互斥，请只选一种")
	}
	return nil
}

func CompileInteraction(sel string, p InteractionProps, b *CSSBuckets) {

	hover := p.HoverEffect
	if p.HoverLift && hover == "" {
		hover = "lift"
	}
	var decls []string
	// 三条动效（入场 / 循环 / 滚动叙事）各占一类动画项，按这里 append 的顺序生成四个
	// 列表属性；timeline / range 逐项给出，不靠字符串拼接的位置猜。
	var anims []animEntry

	if p.Entrance != "" {
		kf := EffectKeyframeName(KindEntrance, p.Entrance)
		dur := entranceDurationCSS(p.EntranceDuration)
		entry := animEntry{easing: "ease"}
		if p.EntranceDelay > 0 {
			entry.shorthand = fmt.Sprintf("%s %s ease %.1fs backwards", kf, dur, p.EntranceDelay)
		} else {
			entry.shorthand = fmt.Sprintf("%s %s ease backwards", kf, dur)
		}
		switch p.EntranceEasing {
		case "classic":
		case "soft":
			entry.override = SpringSoftCurve
		case "bouncy":
			entry.override = SpringBouncyCurve
		case "circ-out":
			entry.override = EaseOutCirc
		case "circ-in-out":
			entry.override = EaseInOutCirc
		case "back-out":
			entry.override = EaseOutBack
		case "quint-in-out":
			entry.override = EaseInOutQuint
		default:
			entry.override = SpringStandardCurve
		}
		// 滚动显现只驱动入场动画。循环动画在下面单独占一项，那个位置的时间线必须是 auto。
		if p.ScrollReveal == "reveal" {
			entry.timeline = "view()"
			entry.rangeVal = "entry 0% entry 60%"
		}
		anims = append(anims, entry)
		b.NeedKeyframes(kf)
	}

	if p.LoopEffect != "" {
		anims = append(anims, animEntry{
			shorthand: EffectKeyframeName(KindLoop, p.LoopEffect) + " 2.4s ease-in-out infinite",
			easing:    "ease-in-out",
		})
		b.NeedKeyframes(EffectKeyframeName(KindLoop, p.LoopEffect))
	}

	if p.ScrollStory != "" {
		anims = append(anims, animEntry{
			shorthand: EffectKeyframeName(KindStory, p.ScrollStory) + " linear both",
			easing:    "linear",
			timeline:  "view()",
			rangeVal:  "entry 0% exit 100%",
		})
		b.NeedKeyframes(EffectKeyframeName(KindStory, p.ScrollStory))
	}

	decls = append(decls, animLists(anims)...)

	if p.Sticky {
		top := p.StickyTop
		if top == "" {
			top = "0"
		}
		decls = append(decls, "position: sticky", "top: "+top)
	}

	needTransition := (hover != "" && hover != "underline" && hover != "shine" && !strings.HasPrefix(hover, "img-")) || p.ActiveEffect != ""
	if needTransition {
		decls = append(decls, "transition: transform 0.25s ease, box-shadow 0.25s ease")
	}
	if len(decls) > 0 {
		b.Add(BreakpointDesktop, sel, decls)
	}

	if hover != "" {

		switch hover {
		case "img-zoom":
			b.Add(BreakpointDesktop, sel+" img", []string{"transition: transform .3s ease"})
			b.AddHover(sel+":hover img", []string{"transform: scale(1.06)"})
		case "img-gray":
			b.Add(BreakpointDesktop, sel+" img", []string{"filter: grayscale(1)", "transition: filter .4s ease"})
			b.AddHover(sel+":hover img", []string{"filter: grayscale(0)"})
		case "img-zoom-out":
			b.Add(BreakpointDesktop, sel+" img", []string{"transform: scale(1.1)", "transition: transform .35s ease"})
			b.AddHover(sel+":hover img", []string{"transform: scale(1)"})
		case "img-blur":
			b.Add(BreakpointDesktop, sel+" img", []string{"filter: blur(3px)", "transition: filter .35s ease"})
			b.AddHover(sel+":hover img", []string{"filter: blur(0)"})
		case "img-bright":
			b.Add(BreakpointDesktop, sel+" img", []string{"transition: filter .35s ease"})
			b.AddHover(sel+":hover img", []string{"filter: brightness(1.15) saturate(1.08)"})
		case "img-sepia":
			b.Add(BreakpointDesktop, sel+" img", []string{"filter: sepia(.75)", "transition: filter .4s ease"})
			b.AddHover(sel+":hover img", []string{"filter: none"})
		case "img-hue":

			b.Add(BreakpointDesktop, sel+" img", []string{"transition: filter .5s ease"})
			b.AddHover(sel+":hover img", []string{"filter: hue-rotate(120deg)"})
		case "img-rotate":
			b.Add(BreakpointDesktop, sel+" img", []string{"transition: transform .35s ease"})
			b.AddHover(sel+":hover img", []string{"transform: scale(1.08) rotate(3deg)"})
		case "img-flip":
			b.Add(BreakpointDesktop, sel+" img", []string{"transition: transform .5s ease"})
			b.AddHover(sel+":hover img", []string{"transform: perspective(600px) rotateY(180deg)"})
		case "shine":

			b.Add(BreakpointDesktop, sel, []string{"position: relative", "overflow: hidden"})
			b.Add(BreakpointDesktop, sel+"::after", []string{
				"content: ''", "position: absolute", "top: 0", "left: -75%",
				"width: 50%", "height: 100%",
				"background: linear-gradient(120deg, transparent, rgba(255,255,255,.55), transparent)",
				"transform: skewX(-20deg)", "transition: left .6s ease",
			})
			b.AddHover(sel+":hover::after", []string{"left: 125%"})
		}
		hoverDecls := hoverTriggerDecls(hover)
		if len(hoverDecls) > 0 {
			b.AddHover(sel+":hover", hoverDecls)
		}

		if hover == "underline" {
			b.Add(BreakpointDesktop, sel+"::after", []string{
				"content: ''", "display: block", "height: 2px",
				"width: 0", "background: currentColor",
				"transition: width 0.3s ease",
			})
			b.AddHover(sel+":hover::after", []string{"width: 100%"})
		}
	}

	if fx := p.ActiveEffect; fx != "" {
		if decls := activeTriggerDecls(fx); len(decls) > 0 {
			b.AddActive(sel+":active", decls)
		}
	}
}

const glowColorFallback = "#3b82f6"

func glowRing(alpha string) string {
	return "0 0 0 3px color-mix(in srgb, var(--sky-c-primary, " + glowColorFallback + ") " + trimAlpha(alpha) + ", transparent)"
}

func glowHalo(alpha string, blur ...string) string {
	b := "24px"
	if len(blur) > 0 {
		b = blur[0]
	}
	return "0 0 " + b + " color-mix(in srgb, var(--sky-c-primary, " + glowColorFallback + ") " + trimAlpha(alpha) + ", transparent)"
}

func trimAlpha(a string) string {
	if v, err := strconv.ParseFloat(a, 64); err == nil {
		return strconv.FormatFloat(v*100, 'f', -1, 64) + "%"
	}
	return "35%"
}

func hoverTriggerDecls(effect string) []string {
	switch effect {
	case "lift":
		return []string{"transform: translateY(-6px)", "box-shadow: 0 12px 24px rgba(0,0,0,.12)"}
	case "scale":
		return []string{"transform: scale(1.04)"}
	case "glow":

		return []string{"box-shadow: " + glowRing("0.35") + ", " + glowHalo("0.25")}
	case "shadow":
		return []string{"box-shadow: 0 16px 40px rgba(0,0,0,.18)"}
	case "sink":
		return []string{"transform: translateY(4px)"}
	case "grow":
		return []string{"transform: scale(1.06)"}
	case "border-glow":
		return []string{"box-shadow: " + glowRing("0.28")}
	case "text-glow":
		return []string{"text-shadow: 0 0 12px currentColor"}
	case "skew":
		return []string{"transform: skewX(-4deg)"}
	case "tilt":
		return []string{"transform: perspective(600px) rotateX(4deg) rotateY(-4deg) translateY(-2px)"}
	case "underline":
		return nil
	}
	return nil
}

func activeTriggerDecls(effect string) []string {
	switch effect {
	case "press":
		return []string{"transform: scale(0.96)"}
	case "sink":
		return []string{"transform: translateY(2px)"}
	case "pop":
		return []string{"transform: scale(1.03)"}
	case "glow":
		return []string{"box-shadow: " + glowRing("0.4") + ", " + glowHalo("0.3", "20px")}
	case "ring":
		return []string{"box-shadow: 0 0 0 6px color-mix(in srgb, var(--sky-c-primary, " + glowColorFallback + ") 18%, transparent)"}
	}
	return nil
}

var InteractionControlFields = []string{"interaction.entrance", "interaction.entranceDelay", "interaction.entranceEasing", "interaction.scrollStory", "interaction.hoverLift"}
