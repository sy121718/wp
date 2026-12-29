package core

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// 逐条动效轨道的尺寸上限。数量与字符串都设硬上限，避免一条 doc 把产物撑到不可用，
// 同时让编译期校验的错误都能指到具体轨道与帧。
const (
	maxAnimationTracks = 24
	maxTrackFrames     = 40
	maxTrackNameLen    = 40
	maxTrackValueLen   = 200
)

// AnimationTrack 是一条可独立配置的关键帧轨道。
// 只存描述事实（时长、缓动、帧、滚动绑定），不含任何脚本或选择器片段。
type AnimationTrack struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Name       string           `json:"name,omitempty" l10n:"-"`
	Preset     string           `json:"preset,omitempty" l10n:"-"`
	DurationMs int              `json:"durationMs,omitempty"`
	Easing     string           `json:"easing,omitempty" l10n:"-"`
	DelayMs    int              `json:"delayMs,omitempty"`
	Iterations string           `json:"iterations,omitempty" l10n:"-"`
	FromX      string           `json:"fromX,omitempty" l10n:"-"`
	ToX        string           `json:"toX,omitempty" l10n:"-"`
	StaggerMs  int              `json:"staggerMs,omitempty"`
	Frames     []AnimationFrame `json:"frames,omitempty"`
	Scroll     *AnimationScroll `json:"scroll,omitempty"`
}

// AnimationFrame 是关键帧的一站：offset 是 0~100 的百分比，三项取值都是空则跳过该站。
type AnimationFrame struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Offset    float64 `json:"offset"`
	Transform string  `json:"transform,omitempty" l10n:"-"`
	Opacity   string  `json:"opacity,omitempty" l10n:"-"`
	Filter    string  `json:"filter,omitempty" l10n:"-"`
}

// AnimationScroll 把轨道绑到 CSS 滚动时间线。一次触发用 once:true，
// 此时产物为 view() 时间线加 entry 区间，不注册任何 JS 监听器。
type AnimationScroll struct {
	Trigger string `json:"trigger,omitempty" l10n:"-"`
	Start   string `json:"start,omitempty" l10n:"-"`
	End     string `json:"end,omitempty" l10n:"-"`
	Scrub   bool   `json:"scrub,omitempty"`
	Once    bool   `json:"once,omitempty"`
}

// expandTrack 仅为未显式配置关键帧的预设展开默认帧。
func expandTrack(t AnimationTrack) (AnimationTrack, error) {
	if len(t.Frames) > 0 {
		return t, nil
	}
	switch t.Preset {
	case "rotate":
		t.Frames = []AnimationFrame{{Transform: "rotate(0deg)"}, {Offset: 100, Transform: "rotate(360deg)"}}
	case "pulse":
		t.Frames = []AnimationFrame{{Transform: "scale(1)"}, {Offset: 50, Transform: "scale(1.08)"}, {Offset: 100, Transform: "scale(1)"}}
	case "stagger":
		t.Frames = []AnimationFrame{{Transform: "translateY(24px)", Opacity: "0"}, {Offset: 100, Transform: "translateY(0px)", Opacity: "1"}}
	}
	if t.Preset != "marquee" {
		return t, nil
	}
	from, err := strconv.ParseFloat(t.FromX, 64)
	if err != nil || math.IsNaN(from) || from < -200 || from > 200 {
		return t, fmt.Errorf("跑马灯起点 fromX 须为 -200~200 的数字: %q", t.FromX)
	}
	to, err := strconv.ParseFloat(t.ToX, 64)
	if err != nil || math.IsNaN(to) || to < -200 || to > 200 {
		return t, fmt.Errorf("跑马灯终点 toX 须为 -200~200 的数字: %q", t.ToX)
	}
	if t.StaggerMs < 0 || t.StaggerMs > 5000 {
		return t, fmt.Errorf("错峰 staggerMs 超出 0~5000: %d", t.StaggerMs)
	}
	frames := make([]AnimationFrame, 0, 3)
	for i := 0; i <= 2; i++ {
		p := float64(i) / 2
		x := from + (to-from)*p
		frames = append(frames, AnimationFrame{
			Offset:    p * 100,
			Transform: "translateX(" + formatTrackNumber(x) + "%)",
		})
	}
	out := t
	out.Frames = frames
	return out, nil
}

func formatTrackNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// 轨道安全判据：所有这些函数都只接受封闭枚举或带数字界限的简单值，
// 不把作者字符串直接放进 CSS，也不允许脚本协议进入产物。
var (
	trackNumberRe = regexp.MustCompile(`^-?[0-9]+(?:\.[0-9]+)?(px|em|rem|%|vw|vh|deg)?$`)
	trackFilterRe = regexp.MustCompile(`^(none|blur\([0-9.]+(px|rem|em)?\)( brightness\([0-9]+(\.[0-9]+)?\))?|brightness\([0-9.]+\)|opacity\([0-9.]+\)|grayscale\([0-9.]+\)|sepia\([0-9.]+\)|saturate\([0-9.]+\)|hue-rotate\(-?[0-9.]+deg\))$`)
	trackScrollRe = regexp.MustCompile(`^[a-z][a-z0-9 -]{0,39}$`)
)

var allowedTrackEasing = map[string]string{
	"":             "linear",
	"linear":       "linear",
	"ease":         "ease",
	"ease-in":      "ease-in",
	"ease-out":     "ease-out",
	"ease-in-out":  "ease-in-out",
	"spring":       SpringStandardCurve,
	"soft":         SpringSoftCurve,
	"bouncy":       SpringBouncyCurve,
	"circ-out":     EaseOutCirc,
	"circ-in-out":  EaseInOutCirc,
	"back-out":     EaseOutBack,
	"quint-in-out": EaseInOutQuint,
}

func safeTrackName(name string) bool {
	if len(name) > maxTrackNameLen {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == ' ') {
			return false
		}
	}
	return true
}

func safeTrackValue(v string) bool {
	return v != "" && len(v) <= maxTrackValueLen && IsSafeCSSValue(v) && trackFilterRe.MatchString(v)
}

// safeTrackTransform 只接受 transform 函数白名单：不接受 var()、url()、表达式，
// 也不接受分号/花括号这类能提前结束声明的字符。
func safeTrackTransform(v string) bool {
	if v == "" || len(v) > maxTrackValueLen || !IsSafeCSSValue(v) {
		return false
	}
	// 逐字符拆出「函数名(参数)」，函数名与参数都走白名单；
	// 整体只接受函数名之间用空白分隔，不接受嵌套、逗号分隔的多段表达式。
	i, end := 0, len(v)
	count := 0
	for i < end {
		for i < end && (v[i] == ' ' || v[i] == '\t') {
			i++
		}
		if i == end {
			break
		}
		open := strings.IndexByte(v[i:], '(')
		if open <= 0 {
			return false
		}
		open += i
		name := v[i:open]
		switch name {
		case "translate", "translateX", "translateY", "translate3d",
			"scale", "scaleX", "scaleY", "scale3d",
			"rotate", "rotateX", "rotateY", "rotate3d",
			"skew", "skewX", "skewY":
		default:
			return false
		}
		close := strings.IndexByte(v[open+1:], ')')
		if close < 0 {
			return false
		}
		close += open + 1
		if strings.ContainsAny(v[open+1:close], "(){};<>") {
			return false
		}
		for _, a := range strings.Split(v[open+1:close], ",") {
			if !trackNumberRe.MatchString(strings.TrimSpace(a)) {
				return false
			}
		}
		i = close + 1
		count++
	}
	return count > 0
}

func validateAnimationTracks(tracks []AnimationTrack) error {
	if len(tracks) == 0 {
		return nil
	}
	if len(tracks) > maxAnimationTracks {
		return fmt.Errorf("动效轨道数 %d 超出上限 %d", len(tracks), maxAnimationTracks)
	}
	var totalFrames int
	for i, t := range tracks {
		at := func(detail string) error { return fmt.Errorf("动效轨道 %d: %s", i+1, detail) }
		if t.Name == "" || !safeTrackName(t.Name) {
			return at(fmt.Sprintf("轨道名非法: %q", t.Name))
		}
		switch t.Preset {
		case "", "marquee", "rotate", "pulse", "stagger":
		default:
			return at(fmt.Sprintf("未知轨道预设: %q", t.Preset))
		}
		// 预设参数同样在校验期拦住，不能把校验推给编译期静默跳过。
		t, err := expandTrack(t)
		if err != nil {
			return at(err.Error())
		}
		if t.StaggerMs < 0 || t.StaggerMs > 5000 {
			return at(fmt.Sprintf("错峰 staggerMs 超出 0~5000: %d", t.StaggerMs))
		}
		if t.DurationMs < 0 || t.DurationMs > 120000 {
			return at(fmt.Sprintf("时长 durationMs 超出 0~120000: %d", t.DurationMs))
		}
		if t.DelayMs < 0 || t.DelayMs > 120000 {
			return at(fmt.Sprintf("延迟 delayMs 超出 0~120000: %d", t.DelayMs))
		}
		if _, ok := allowedTrackEasing[t.Easing]; !ok {
			return at(fmt.Sprintf("无效缓动: %q", t.Easing))
		}
		switch t.Iterations {
		case "", "infinite":
		default:
			n, err := strconv.Atoi(t.Iterations)
			if err != nil || n < 1 || n > 1000 {
				return at(fmt.Sprintf("播放次数 iterations 非法: %q", t.Iterations))
			}
		}
		totalFrames += len(t.Frames)
		if t.Scroll != nil {
			if t.Scroll.Trigger != "" && !trackScrollRe.MatchString(t.Scroll.Trigger) {
				return at(fmt.Sprintf("滚动触发标识非法: %q", t.Scroll.Trigger))
			}
			for _, v := range []string{t.Scroll.Start, t.Scroll.End} {
				if v == "" {
					continue
				}
				if len(v) > 40 || strings.ContainsAny(v, "{};<>") || !IsSafeCSSValue(v) {
					return at(fmt.Sprintf("滚动区间非法: %q", v))
				}
			}
		}
		for j, f := range t.Frames {
			af := func(detail string) error { return at(fmt.Sprintf("第 %d 帧: %s", j+1, detail)) }
			if f.Offset < 0 || f.Offset > 100 {
				return af(fmt.Sprintf("offset 超出 0~100: %v", f.Offset))
			}
			if f.Transform != "" && !safeTrackTransform(f.Transform) {
				return af(fmt.Sprintf("transform 非法: %q", f.Transform))
			}
			// opacity 是数值而不是 CSS 字符串：这里只接受 0~1 的十进制小数。
			if f.Opacity != "" {
				if len(f.Opacity) > 8 || !trackNumberRe.MatchString(f.Opacity) {
					return af(fmt.Sprintf("opacity 须为 0~1: %q", f.Opacity))
				}
				n, err := strconv.ParseFloat(f.Opacity, 64)
				if err != nil || n < 0 || n > 1 {
					return af(fmt.Sprintf("opacity 须为 0~1: %q", f.Opacity))
				}
			}
			if f.Filter != "" && !safeTrackValue(f.Filter) {
				return af(fmt.Sprintf("filter 非法: %q", f.Filter))
			}
		}
	}
	if totalFrames > maxTrackFrames {
		return fmt.Errorf("动效关键帧总数 %d 超出上限 %d", totalFrames, maxTrackFrames)
	}
	return nil
}

// trackFrameName 给一条轨道生成稳定、确定性的 @keyframes 名：
// 同一份 props 在任何机器上得到相同产物字节，不依赖随机源或时间。
func trackFrameName(sel string, index int, t AnimationTrack) string {
	sum := sha256.Sum256([]byte(sel + "\x00" + strconv.Itoa(index) + "\x00" + t.Name))
	return "sky-track-" + fmt.Sprintf("%x", sum[:4])
}

// trackDecls 把一条轨道编译成 @keyframes 帧体，并校验每个帧声明。
// 输出前每条声明都过 validateCSSDecl，保证轨道通道与组件 CSS 共用同一道闸门。
func trackDecls(sel string, index int, raw AnimationTrack) (name string, frameDecls []string, err error) {
	t, err := expandTrack(raw)
	if err != nil {
		return "", nil, err
	}
	name = trackFrameName(sel, index, t)
	// 同一 offset 的多帧合并成一帧（如同时给 transform、opacity、filter），
	// offset 排序保证产物确定，不受作者录入顺序影响。
	byOffset := map[float64][]string{}
	var offsets []float64
	for _, f := range t.Frames {
		var props []string
		if f.Transform != "" {
			props = append(props, "transform: "+f.Transform)
		}
		if f.Opacity != "" {
			props = append(props, "opacity: "+f.Opacity)
		}
		if f.Filter != "" {
			props = append(props, "filter: "+f.Filter)
		}
		if len(props) == 0 {
			continue
		}
		for _, d := range props {
			if verr := validateCSSDecl(d); verr != nil {
				return "", nil, verr
			}
		}
		if _, ok := byOffset[f.Offset]; !ok {
			offsets = append(offsets, f.Offset)
		}
		byOffset[f.Offset] = append(byOffset[f.Offset], props...)
	}
	sort.Float64s(offsets)
	frames := make([]string, 0, len(offsets))
	for _, off := range offsets {
		frames = append(frames, formatTrackNumber(off)+"% { "+strings.Join(byOffset[off], "; ")+" }")
	}
	if len(frames) == 0 {
		return "", nil, nil
	}
	return name, frames, nil
}

// trackAnimEntry 把一条轨道的时长、缓动、次数、滚动绑定折算成动画列表项。
// easing 落在 override 上，使 animLists 逐项对齐输出 animation-timing-function。
func trackAnimEntry(name string, t AnimationTrack) animEntry {
	dur := "0.6s"
	if t.DurationMs > 0 {
		dur = formatTrackNumber(float64(t.DurationMs)/1000) + "s"
	}
	easing := allowedTrackEasing[t.Easing]
	iterations := "1"
	if t.Iterations == "infinite" {
		iterations = "infinite"
	} else if t.Iterations != "" {
		iterations = t.Iterations
	}
	entry := animEntry{
		shorthand: name + " " + dur + " " + easing + " " + iterations + " both",
		easing:    easing,
	}
	if strings.HasPrefix(easing, "linear(") || strings.HasPrefix(easing, "cubic-bezier(") {
		entry.override = easing
	}
	if t.Scroll != nil && (t.Scroll.Scrub || t.Scroll.Once) {
		entry.timeline = "view()"
		if t.Scroll.Trigger == "section" && t.Scroll.Scrub {
			entry.timeline = "--sky-section"
			entry.rangeVal = "contain 0% contain 100%"
		} else if t.Scroll.Once {
			entry.rangeVal = "entry 0% entry 100%"
		} else if t.Scroll.Start != "" {
			entry.rangeVal = t.Scroll.Start
			if t.Scroll.End != "" {
				entry.rangeVal += " " + t.Scroll.End
			}
		} else {
			entry.rangeVal = "entry 0% exit 100%"
		}
	}
	return entry
}

var (
	typographyLenRe   = regexp.MustCompile(`^[0-9.]+(px|rem|em|vw|%)?$`)
	typographyClampRe = regexp.MustCompile(`^clamp\([0-9.]+(px|rem|em|vw),\s*[0-9.]+(px|rem|em|vw),\s*[0-9.]+(px|rem|em|vw)\)$`)
)

func isTypographyValue(v string) bool {
	return len(v) <= 40 && (typographyLenRe.MatchString(v) || typographyClampRe.MatchString(v))
}

type InteractionProps struct {
	Entrance string `json:"entrance,omitempty" l10n:"-"`

	EntranceDelay float64 `json:"entranceDelay,omitempty"`

	EntranceDuration string `json:"entranceDuration,omitempty" l10n:"-"`

	EntranceEasing string `json:"entranceEasing,omitempty" l10n:"-"`

	ScrollReveal string `json:"scrollReveal,omitempty" l10n:"-"`

	PointerEffect string `json:"pointerEffect,omitempty" l10n:"-"`

	HoverEffect string `json:"hoverEffect,omitempty" l10n:"-"`
	HoverTint   string `json:"hoverTint,omitempty" l10n:"-"`

	LoopEffect string `json:"loopEffect,omitempty" l10n:"-"`

	ScrollStory string `json:"scrollStory,omitempty" l10n:"-"`

	ActiveEffect string `json:"activeEffect,omitempty" ct:"select,=无,press=按下缩小,sink=按下下沉,pop=按下放大,glow=按下发光,sec=motion,label=按压反馈" l10n:"-"`

	// AnimationTracks 逐条关键帧轨道。字段是手写的切片而不是 ct tag 生成控件：
	// 数组项由检查器的结构化面板负责，后端只在这里给出类型与校验入口。
	AnimationTracks []AnimationTrack `json:"animationTracks,omitempty"`
	TracksDisabled  bool             `json:"tracksDisabled,omitempty"`

	HoverLift bool `json:"hoverLift,omitempty"`

	Sticky bool `json:"sticky,omitempty"`

	StickyTop string `json:"stickyTop,omitempty" l10n:"-"`

	CursorText string `json:"cursorText,omitempty" l10n:"-"`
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
		"parallax": true,
		// 随滚动横扫揭示（参考 monopo.vn / dala 逐行擦除揭示）。
		"curtain": true}
	allowedHoverEffect = map[string]bool{"": true, "lift": true, "scale": true, "glow": true, "shadow": true, "underline": true, "shine": true,
		"sink": true, "grow": true, "border-glow": true, "text-glow": true, "skew": true,
		"card-glow": true, "card-light": true, "wipe-up": true,
		"img-zoom": true, "img-zoom-out": true, "img-gray": true, "img-blur": true, "img-bright": true, "img-sepia": true, "img-rotate": true, "img-flip": true,
		"img-hue": true,
		// 3D 倾斜（来源 Motion Prompt #1-124 的“指针处有透视差”思路，去掉光标跟随，
		// 只保留纯 CSS 的固定角度透视，保证无 JS、触屏可降级）。
		"tilt": true,
		// 硬影抬升与悬停回正：配合 SurfaceBrutal 与 AdvancedProps.Rotate。
		"hard-lift": true, "straighten": true}
	allowedLoopEffect = map[string]bool{"": true, "pulse": true, "float": true, "drift": true, "shake": true, "jello": true, "heartbeat": true, "blob": true, "flash": true, "rubber-band": true, "swing": true, "tada": true, "wobble": true, "head-shake": true, "bounce": true, "glow": true, "spin": true,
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
	// 分层舞台只提供时间线，实际关键帧来自子节点的可编辑轨道。
	if kind == KindStory && name == "stage" {
		return true
	}
	allowed, ok := effectNames[kind]
	if !ok {
		return false
	}
	return allowed[name]
}

var interactionFieldChecks = []func(p InteractionProps) string{
	func(p InteractionProps) string {
		if !allowedPointerEffect[p.PointerEffect] {
			return fmt.Sprintf("无效的指针动效: %q", p.PointerEffect)
		}
		return ""
	},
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
			return fmt.Sprintf("无效的入场缓动: %q", p.EntranceEasing)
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
			return fmt.Sprintf("无效的滚动叙事: %q", p.ScrollStory)
		}
		return ""
	},
	func(p InteractionProps) string {
		if p.HoverTint != "" && !cardTint.MatchString(p.HoverTint) {
			return "无效的悬浮光影颜色"
		}
		if !allowedHoverEffect[p.HoverEffect] {
			return fmt.Sprintf("无效的悬浮效果: %q", p.HoverEffect)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !allowedActiveEffect[p.ActiveEffect] {
			return fmt.Sprintf("无效的按压反馈: %q", p.ActiveEffect)
		}
		return ""
	},
	func(p InteractionProps) string {
		if !EffectAllowed(KindLoop, p.LoopEffect) {
			return fmt.Sprintf("无效的循环动画: %q", p.LoopEffect)
		}
		return ""
	},
	func(p InteractionProps) string {
		if p.StickyTop != "" && !IsSafeCSSValue(p.StickyTop) {
			return fmt.Sprintf("无效的吸顶偏移: %q", p.StickyTop)
		}
		return ""
	},
	func(p InteractionProps) string {
		if len([]rune(p.CursorText)) > 20 {
			return "光标提示词过长（上限 20 字）"
		}
		if strings.ContainsAny(p.CursorText, "<>\"'\r\n") {
			return "光标提示词包含非法字符"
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
	if err = validateAnimationTracks(p.AnimationTracks); err != nil {
		return err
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
		// 用 entry 0% cover 22%（按视口高度 22% 收口），避免大区块用 entry 60% 滚大半屏才显形。
		if p.ScrollReveal == "reveal" {
			entry.timeline = "view()"
			entry.rangeVal = "entry 0% cover 22%"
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

	if p.ScrollStory == "stage" {
		compileScrollStage(sel, b)
	} else if p.ScrollStory != "" {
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

	needTransition := (hover != "" && hover != "underline" && hover != "shine" && hover != "wipe-up" && !strings.HasPrefix(hover, "img-")) || p.ActiveEffect != ""
	if needTransition {
		tr := "transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out), box-shadow var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"
		if hover == "straighten" {
			tr += ", rotate var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"
		}
		decls = append(decls, "transition: "+tr)
	}
	if len(decls) > 0 {
		b.AddLocal(BreakpointDesktop, sel, decls)
	}

	// 逐条轨道在预设规则之后落地：同选择器同特异度时后写者胜，
	// 显式配置的轨道覆盖预设动画，符合「用户逐条配置优先」的预期。
	// 所有轨道合成一条 animation 简写，多轨同时播放；列表属性按 animLists 的写法逐项对齐。
	var trackAnims []animEntry
	var trackDelays []string
	var independent []animEntry
	var independentDelays []string
	for i, t := range p.AnimationTracks {
		if p.TracksDisabled {
			break
		}
		name, frameDecls, terr := trackDecls(sel, i, t)
		if terr != nil || name == "" {
			// ValidateInteraction 已经挡住非法轨道；这里是编译期的最后一道闸，
			// 静默跳过比产出非法 CSS 更安全。
			continue
		}
		b.AddKeyframesDecls(name, frameDecls)
		trackAnims = append(trackAnims, trackAnimEntry(name, t))
		delay := "0s"
		if t.DelayMs > 0 {
			delay = formatTrackNumber(float64(t.DelayMs)/1000) + "s"
		}
		if t.StaggerMs > 0 {
			// 节点位置由编译器提供，独立样式预览缺少上下文时从零开始。
			delay = "calc(" + delay + " + var(--sky-track-index, 0) * " +
				formatTrackNumber(float64(t.StaggerMs)/1000) + "s)"
		}
		trackDelays = append(trackDelays, delay)
		if entry := trackAnims[len(trackAnims)-1]; entry.timeline != "--sky-section" {
			independent = append(independent, entry)
			independentDelays = append(independentDelays, delay)
		}
	}
	// 舞台关闭、降级或缺少合适祖先时，仍按原顺序播放独立轨道。
	if len(independent) > 0 {
		b.AddLocal(BreakpointDesktop, sel, append(animLists(independent), "animation-delay: "+strings.Join(independentDelays, ", ")))
	}
	if len(independent) > 0 || len(anims) > 0 {
		// 缩短动画时长无法消除交错延迟和滚动时间线，减少动态时直接展示正文。
		b.motionRule("@media (prefers-reduced-motion: reduce)", sel, []string{"animation: none"})
	}
	if len(independent) != len(trackAnims) {
		b.motionRule(stageActive, sel, append(animLists(trackAnims), "animation-delay: "+strings.Join(trackDelays, ", ")))
	}

	if hover != "" {

		switch hover {
		case "card-glow", "card-light":
			compileCardGlow(sel, p, b)
		case "hard-lift":
			tint := "var(--sky-c-primary, #ff5c8a)"
			if cardTint.MatchString(p.HoverTint) {
				tint = p.HoverTint
			}
			b.AddLocalHover(sel+":hover", []string{
				"transform: translate(-3px, -3px)",
				"box-shadow: 9px 11px 0 " + tint,
			})
		case "img-zoom":
			b.AddLocal(BreakpointDesktop, sel+" img", []string{"transition: transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.motionRule(hoverMotion, sel+":hover img", []string{"transform: scale(1.06)"})
		case "img-gray":
			b.AddLocal(BreakpointDesktop, sel+" img", []string{"filter: grayscale(1)", "transition: filter var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.AddLocalHover(sel+":hover img", []string{"filter: grayscale(0)"})
		case "img-zoom-out":
			b.AddLocal(BreakpointDesktop, sel+" img", []string{"transform: scale(1.1)", "transition: transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.AddLocalHover(sel+":hover img", []string{"transform: scale(1)"})
		case "img-blur":
			b.AddLocal(BreakpointDesktop, sel+" img", []string{"filter: blur(3px)", "transition: filter var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.AddLocalHover(sel+":hover img", []string{"filter: blur(0)"})
		case "img-bright":
			b.AddLocal(BreakpointDesktop, sel+" img", []string{"transition: filter var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.AddLocalHover(sel+":hover img", []string{"filter: brightness(1.15) saturate(1.08)"})
		case "img-sepia":
			b.AddLocal(BreakpointDesktop, sel+" img", []string{"filter: sepia(.75)", "transition: filter var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.AddLocalHover(sel+":hover img", []string{"filter: none"})
		case "img-hue":

			b.AddLocal(BreakpointDesktop, sel+" img", []string{"transition: filter var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.AddLocalHover(sel+":hover img", []string{"filter: hue-rotate(120deg)"})
		case "img-rotate":
			b.AddLocal(BreakpointDesktop, sel+" img", []string{"transition: transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.AddLocalHover(sel+":hover img", []string{"transform: scale(1.08) rotate(3deg)"})
		case "img-flip":
			b.AddLocal(BreakpointDesktop, sel+" img", []string{"transition: transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"})
			b.AddLocalHover(sel+":hover img", []string{"transform: perspective(600px) rotateY(180deg)"})
		case "shine":

			b.AddLocal(BreakpointDesktop, sel, []string{"position: relative", "overflow: clip"})
			b.AddLocal(BreakpointDesktop, sel+"::after", []string{
				"content: ''", "position: absolute", "top: 0", "left: -75%",
				"width: 50%", "height: 100%",
				"background: linear-gradient(120deg, transparent, rgba(255,255,255,.55), transparent)",
				"transform: skewX(-20deg)", "transition: left var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)",
			})
			b.AddLocalHover(sel+":hover::after", []string{"left: 125%"})
		case "wipe-up":
			// 底部向上擦除填充（参考 dala.craftedbygc.com 按钮 hover）。
			b.AddLocal(BreakpointDesktop, sel, []string{
				"background-image: linear-gradient(to top, color-mix(in srgb, var(--sky-c-primary, #3b82f6) 22%, transparent) 50%, transparent 50%)",
				"background-size: 100% 200%",
				"background-position: 0 0%",
				"transition: background-position var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out), transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)",
			})
			b.AddLocalHover(sel+":hover", []string{
				"background-position: 0 100%",
				"transform: translateY(-2px)",
			})
		}
		hoverDecls := hoverTriggerDecls(hover)
		if len(hoverDecls) > 0 {
			b.AddLocalHover(sel+":hover", hoverDecls)
		}

		if hover == "underline" {
			b.AddLocal(BreakpointDesktop, sel+"::after", []string{
				"content: ''", "display: block", "height: 2px",
				"width: 0", "background: currentColor",
				"transition: width var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)",
			})
			b.AddLocalHover(sel+":hover::after", []string{"width: 100%"})
		}
	}

	if fx := p.ActiveEffect; fx != "" {
		if decls := activeTriggerDecls(fx); len(decls) > 0 {
			b.AddLocalActive(sel+":active", decls)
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
	case "straighten":
		return []string{"rotate: 0deg", "transform: translateY(-4px)"}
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

func (c *RenderContext) compileStagger(id string, p InteractionProps) {
	if p.TracksDisabled {
		return
	}
	for _, track := range p.AnimationTracks {
		if track.StaggerMs > 0 {
			c.CSS.AddLocal(BreakpointDesktop, "."+NodeClass(id), []string{"--sky-track-index: " + strconv.Itoa(c.MotionIndex)})
			return
		}
	}
}
