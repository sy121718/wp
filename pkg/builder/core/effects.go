package core

import (
	"strconv"
	"strings"
)

const (
	SurfaceGlass    = "glass"
	SurfaceLiquid   = "liquid"
	SurfaceNeumorph = "neumorph"
	SurfaceGrain    = "grain"
	SurfaceBrutal   = "brutal"
)

var allowedSurface = map[string]bool{"": true, SurfaceGlass: true, SurfaceLiquid: true, SurfaceNeumorph: true, SurfaceGrain: true, SurfaceBrutal: true}

func CompileSurface(sel string, surface string, b *CSSBuckets) {
	whereSel := ":where(" + sel + ")"
	switch surface {
	case SurfaceGlass:
		b.AddLocal(BreakpointDesktop, sel, []string{
			"backdrop-filter: blur(12px)",
		})
		// 默认玻璃底色与边框放在 :where(sel)（特异度 0,0,0）：
		// 作者没设背景时自动生效，一旦作者显式配了深色/渐变背景（0,1,0），则保留作者底色。
		b.AddLocal(BreakpointDesktop, whereSel, []string{
			"background: var(--sky-glass-bg, rgba(255,255,255,.55))",
			"border: 1px solid var(--sky-glass-border, rgba(255,255,255,.45))",
		})
	case SurfaceLiquid:
		b.AddLocal(BreakpointDesktop, sel, []string{
			"backdrop-filter: blur(16px) saturate(1.6)",
			"box-shadow: inset 0 1px 1px rgba(255,255,255,.65), inset 0 -1px 2px rgba(0,0,0,.06), 0 8px 32px rgba(0,0,0,.12)",
		})
		b.AddLocal(BreakpointDesktop, whereSel, []string{
			"background: var(--sky-glass-bg, rgba(255,255,255,.45))",
			"border: 1px solid var(--sky-glass-border, rgba(255,255,255,.55))",
		})
	case SurfaceNeumorph:
		b.AddLocal(BreakpointDesktop, sel, []string{
			"box-shadow: 8px 8px 16px var(--sky-neu-dark, rgba(163,177,198,.6)), -8px -8px 16px var(--sky-neu-light, rgba(255,255,255,.9))",
		})
		b.AddLocal(BreakpointDesktop, whereSel, []string{
			"background: var(--sky-neu-bg, #e9edf2)",
			"border: 1px solid transparent",
		})
	case SurfaceGrain:
		// 纯 CSS 微粒质感纹理（参考 dala / monopo 暗纹质感）：不占 ::before/::after，也不覆盖背景色。
		b.AddLocal(BreakpointDesktop, sel, []string{
			"background-image: radial-gradient(color-mix(in srgb, currentColor 12%, transparent) 1px, transparent 0)",
			"background-size: 4px 4px",
		})
	case SurfaceBrutal:
		// 硬边拼贴（Neo-Brutalism）：粗描边与底色放在 :where(sel)，允许作者显式背景/边框覆盖。
		b.AddLocal(BreakpointDesktop, sel, []string{
			"box-shadow: 5px 6px 0 var(--sky-c-text, #1a1333)",
		})
		b.AddLocal(BreakpointDesktop, whereSel, []string{
			"background: var(--sky-c-surface, #fffaf1)",
			"border: 2px solid var(--sky-c-border, var(--sky-c-text, #1a1333))",
		})
		b.AddLocal(BreakpointMobile, sel, []string{
			"box-shadow: 3px 4px 0 var(--sky-c-text, #1a1333)",
		})
	}

	if surface == SurfaceNeumorph {
		b.AddLocal(BreakpointMobile, sel, []string{
			"box-shadow: 4px 4px 8px var(--sky-neu-dark, rgba(163,177,198,.6)), -4px -4px 8px var(--sky-neu-light, rgba(255,255,255,.9))",
		})
	}

	if surface == SurfaceLiquid {
		b.AddLocal(BreakpointMobile, sel, []string{"backdrop-filter: blur(6px) saturate(1.3)"})
	} else if surface == SurfaceGlass {
		b.AddLocal(BreakpointMobile, sel, []string{"backdrop-filter: blur(8px)"})
	}
}

func FocusRingDecls() []string {
	return []string{
		"border-color: var(--sky-c-primary, #2563eb)",
		"box-shadow: 0 0 0 3px var(--sky-focus-ring, rgba(37,99,235,.15))",
		"outline: none",
	}
}

func FocusTransitionDecl() string {
	return "transition: border-color var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out), box-shadow var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)"
}

// SROnlyDecls 返回保持键盘可聚焦但视觉不可见的通用无障碍隐藏声明。
func SROnlyDecls() []string {
	return []string{
		"position: absolute",
		"width: 1px",
		"height: 1px",
		"margin: 0",
		"padding: 0",
		"border: 0",
		"opacity: 0",
		"pointer-events: none",
	}
}

func BackgroundFlowDecls() []string {
	return []string{
		"background-size: 200% 200%",
		"animation: sky-bg-flow 8s ease infinite",
	}
}

// 三条 descriptor 必须带分号：缺分号时整条 @property 作废，--sky-flow-angle 不注册为
// <angle>，边框流动的角度插值退化成离散跳变（实测见 pkg/builder/core 的同名用例）。
const BorderFlowAngleProperty = "@property --sky-flow-angle {\n  syntax: \"<angle>\";\n  initial-value: 0deg;\n  inherits: false;\n}"

func TextGradientDecls(gradient string) []string {
	return []string{
		"background-image: " + gradient,
		"-webkit-background-clip: text",
		"background-clip: text",
		"color: transparent",
		"-webkit-text-fill-color: transparent",
	}
}

// GradientBorderDecls 生成渐变边框的 ::after 声明（选择器由调用方拼 ::after）。
//
// 不走 border-image：border-collapse:collapse 的表格上它根本不渲染（规范限制，
// 而表格正是渐变边框最常用的地方），而且它会把 border-radius 吃掉。
// mask 方案是两层直角遮罩相减 —— 外层盖满、内层挖掉 content-box，只剩 padding 那圈：
// 元素自身的 background、内容与圆角都不受影响。
func GradientBorderDecls(width, gradient string, flow bool) []string {
	bw := width
	if bw == "" {
		bw = "2px"
	}
	if flow {
		gradient = conicFlowGradient(gradient)
	}
	// 两层写同一个渐变，靠 composite 相减；-webkit- 长写放最后覆盖前者。
	const maskLayers = "linear-gradient(#fff 0 0) content-box, linear-gradient(#fff 0 0)"
	decls := []string{
		`content: ""`,
		"position: absolute",
		"inset: 0",
		"padding: " + bw,
		"background: " + gradient,
		"border-radius: inherit",
		"pointer-events: none",
		"mask: " + maskLayers,
		"mask-composite: exclude",
		"-webkit-mask: " + maskLayers,
		"-webkit-mask-composite: xor",
	}
	if flow {
		decls = append(decls, "animation: sky-border-flow 3s linear infinite")
	}
	return decls
}

// conicFlowGradient 把起始角接到 --sky-flow-angle 上。
// sky-border-flow 关键帧动画的就是这个变量；作者写的 conic-gradient 不引用它，
// 动画在跑而画面纹丝不动 —— 表现就是「开了流动没有效果」。
// 只改写第一个 conic-gradient：多条渐变各有各的角，猜错一条比不动更糟。
func conicFlowGradient(g string) string {
	const marker = "conic-gradient("
	const hook = "from var(--sky-flow-angle, 0deg)"
	i := strings.Index(g, marker)
	if i < 0 {
		return g
	}
	open := i + len(marker)
	// 前导段：到第一个顶层逗号（颜色停止项开始处）为止，起点角只可能在这里。
	end := len(g)
	depth := 0
	for j := open; j < len(g); j++ {
		if g[j] == '(' {
			depth++
			continue
		}
		if g[j] == ')' {
			if depth == 0 {
				end = j
				break
			}
			depth--
			continue
		}
		if g[j] == ',' && depth == 0 {
			end = j
			break
		}
	}
	prelude := g[open:end]
	trimmed := strings.TrimSpace(prelude)
	if from := strings.Index(prelude, "from"); from >= 0 {
		// 作者写了起始角：换成变量，逗号原样留着（hook 不带尾逗号）。
		return g[:open] + prelude[:from] + hook + g[end:]
	}
	// 只写了个裸角度（conic-gradient(30deg, …)）是常见写法：整段让给变量。
	// 否则 30deg 会跟在变量后面变成非法值，整条 background 作废。
	if isBareAngle(trimmed) {
		return g[:open] + hook + g[end:]
	}
	return g[:open] + hook + " " + prelude + g[end:]
}

// isBareAngle 判断一段文本是不是「数字 + 角度单位」。
// 单位里 grad 要在 rad 之前匹配，否则 "180grad" 被判成 rad 的 180g。
func isBareAngle(s string) bool {
	if s == "" {
		return false
	}
	for _, unit := range []string{"deg", "grad", "rad", "turn"} {
		if strings.HasSuffix(s, unit) {
			_, err := strconv.ParseFloat(strings.TrimSuffix(s, unit), 64)
			return err == nil
		}
	}
	return false
}

func BackgroundPatternDecls(kind, color string) []string {
	c := color
	if c == "" || !IsSafeCSSValue(c) {
		c = "rgba(0,0,0,.08)"
	}
	switch kind {
	case "grid":
		return []string{
			"background-image: linear-gradient(" + c + " 1px, transparent 1px), linear-gradient(90deg, " + c + " 1px, transparent 1px)",
			"background-size: 24px 24px",
		}
	case "overlay":
		return []string{
			"background-image: linear-gradient(" + c + " 1px, transparent 1px), linear-gradient(90deg, " + c + " 1px, transparent 1px)",
			"background-size: 8px 8px",
		}
	case "diagonal-stripes":
		return []string{
			"background-image: repeating-linear-gradient(45deg, " + c + " 0 2px, transparent 2px 10px)",
		}
	case "diagonal-lines":
		return []string{
			"background-image: repeating-linear-gradient(-45deg, " + c + " 0 1px, transparent 1px 12px)",
		}
	case "vertical-stripes":
		return []string{
			"background-image: repeating-linear-gradient(90deg, " + c + " 0 2px, transparent 2px 12px)",
		}
	case "horizontal-stripes":
		return []string{
			"background-image: repeating-linear-gradient(0deg, " + c + " 0 2px, transparent 2px 12px)",
		}
	case "zigzag":
		return []string{
			"background-image: linear-gradient(135deg, " + c + " 25%, transparent 25%), linear-gradient(225deg, " + c + " 25%, transparent 25%)",
			"background-size: 20px 20px",
			"background-position: 0 0, 10px 0",
		}
	case "checkerboard":
		return []string{
			"background-image: conic-gradient(" + c + " 25%, transparent 0 50%, " + c + " 0 75%, transparent 0)",
			"background-size: 20px 20px",
		}
	case "triangles":
		return []string{
			"background-image: linear-gradient(45deg, " + c + " 25%, transparent 25%), linear-gradient(-45deg, " + c + " 25%, transparent 25%)",
			"background-size: 24px 24px",
		}
	case "diamond":
		return []string{
			"background-image: conic-gradient(from 45deg, " + c + " 25%, transparent 0 50%, " + c + " 0 75%, transparent 0)",
			"background-size: 24px 24px",
		}
	case "crosses":
		return []string{
			"background-image: radial-gradient(" + c + " 2px, transparent 2px), radial-gradient(" + c + " 2px, transparent 2px)",
			"background-size: 24px 24px",
			"background-position: 0 0, 12px 12px",
		}
	case "plus":
		return []string{
			"background-image: linear-gradient(" + c + " 2px, transparent 2px), linear-gradient(90deg, " + c + " 2px, transparent 2px)",
			"background-size: 24px 24px",
			"background-position: 0 11px, 11px 0",
		}
	case "squares":
		return []string{
			"background-image: linear-gradient(" + c + " 1px, transparent 1px), linear-gradient(90deg, " + c + " 1px, transparent 1px)",
			"background-size: 16px 16px",
			"background-position: center",
		}
	case "circles":
		return []string{
			"background-image: radial-gradient(" + c + " 3px, transparent 3px)",
			"background-size: 24px 24px",
		}
	case "polka":
		return []string{
			"background-image: radial-gradient(" + c + " 3px, transparent 3px), radial-gradient(" + c + " 3px, transparent 3px)",
			"background-size: 28px 28px",
			"background-position: 0 0, 14px 14px",
		}
	case "ripple":
		return []string{
			"background-image: repeating-radial-gradient(circle at 0 0, " + c + " 0 2px, transparent 2px 16px)",
		}
	case "bricks":
		return []string{
			"background-image: linear-gradient(" + c + " 1px, transparent 1px), linear-gradient(90deg, " + c + " 1px, transparent 1px)",
			"background-size: 24px 12px",
			"background-position: 0 0, 12px 0",
		}
	case "rain":
		return []string{
			"background-image: repeating-linear-gradient(70deg, " + c + " 0 1px, transparent 1px 9px)",
		}
	case "honeycomb":
		return []string{
			"background-image: conic-gradient(from 30deg, " + c + " 0 60deg, transparent 60deg 120deg, " + c + " 120deg 180deg, transparent 180deg 240deg, " + c + " 240deg 300deg, transparent 300deg)",
			"background-size: 20px 20px",
		}
	default:
		return []string{
			"background-image: radial-gradient(" + c + " 1px, transparent 1px)",
			"background-size: 16px 16px",
		}
	}
}

func TextStrokeDecls(width, color string) []string {
	return []string{
		"-webkit-text-stroke: " + width + " " + color,
		"paint-order: stroke fill",
	}
}

const (
	SpringStandardCurve = "linear(0, 0.0088 2.86%, 0.0347 5.83%, 0.1413 12.1%, 0.2981 18.6%, 0.4629 24.9%, 0.7415 35%, 0.8683 41.4%, 0.9727 49.5%, 1.0072 53.7%, 1.0209 59.7%, 1.0161 66%, 0.9885 75.4%, 0.9829 80.9%, 0.9854 86.9%, 0.9967 95.1%, 1)"

	SpringSoftCurve = "linear(0, 0.0183 3.18%, 0.0704 6.66%, 0.2247 13.7%, 0.4064 21.4%, 0.5811 29.8%, 0.7642 39.8%, 0.8794 48.9%, 0.9591 58.3%, 1.0015 66.1%, 1.0173 76.1%, 1.0126 84.3%, 1.0017 92.9%, 0.9995 97.1%, 1)"

	SpringBouncyCurve = "linear(0, 0.0272 4.03%, 0.1137 9.06%, 0.2601 14.5%, 0.4021 19.9%, 0.6259 28.8%, 0.7605 36.4%, 0.8379 44.4%, 0.9145 54.1%, 0.9569 62.9%, 0.9836 73.1%, 1.0039 84.4%, 1.0083 89.9%, 1.0011 97.4%, 1)"
)

const (
	EaseExpoOut = "cubic-bezier(0.22, 1, 0.36, 1)"

	EaseSpringOut = "cubic-bezier(0.34, 1.56, 0.64, 1)"

	EaseOutCirc = "cubic-bezier(0.08, 0.82, 0.17, 1)"

	EaseInOutCirc = "cubic-bezier(0.78, 0.14, 0.15, 0.86)"

	EaseOutBack = "cubic-bezier(0.12, 0.4, 0.29, 1.46)"

	EaseInOutQuint = "cubic-bezier(0.86, 0, 0.07, 1)"
)

func SafeAreaDecls(edge string) []string {

	switch edge {
	case "top", "bottom", "left", "right":
	default:
		edge = "bottom"
	}
	return []string{
		"padding-" + edge + ": env(safe-area-inset-" + edge + ", 0px)",
	}
}
