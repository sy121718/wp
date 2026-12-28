package core

import (
	"regexp"
	"strings"
)

// 组件样式声明的唯一白名单。
//
// 组件 .css 模板（ApplyComponentCSSTmpl）在展开变量后必须经这里校验：
// 属性名、声明值、选择器、容器查询参数都只接受本文件定义的形态。
// 原 pkg/builder/style 的 Schema/Compile 从未接入生产，已删除；这里只保留
// 真实消费的判据，避免再造一套“看起来有校验”的空壳。

// safeDeclProps 是组件样式允许声明的属性。新增属性必须同时在这里登记，
// 否则 .css 模板会在编译期失败——这是有意为之：白名单只能从这里放行。
var safeDeclProps = map[string]bool{}

func init() {
	for _, p := range []string{
		// 布局与盒模型
		"display", "position", "top", "right", "bottom", "left", "inset",
		"block-size", "inline-size", "interpolate-size",
		"flex", "flex-direction", "flex-wrap", "flex-grow", "flex-shrink", "flex-basis",
		"align-items", "align-content", "align-self", "justify-content", "justify-items",
		"justify-self", "order", "gap", "row-gap", "column-gap",
		"grid-template-columns", "grid-template-rows", "grid-auto-rows", "grid-auto-flow",
		"grid-column", "grid-row", "grid-area", "place-items", "place-content", "place-self",
		"width", "height", "min-width", "min-height", "max-width", "max-height",
		"margin", "margin-top", "margin-right", "margin-bottom", "margin-left",
		"margin-block", "margin-inline", "margin-inline-start", "margin-inline-end",
		"padding", "padding-top", "padding-right", "padding-bottom", "padding-left",
		"padding-inline-start",
		"box-sizing", "aspect-ratio", "object-fit", "object-position",
		"overflow", "overflow-x", "overflow-y", "overflow-wrap",
		"contain", "contain-intrinsic-size", "container-name", "container-type", "content-visibility",
		"vertical-align",

		// 边框与阴影
		"border", "border-width", "border-style", "border-color", "border-radius",
		"border-top", "border-right", "border-bottom", "border-left",
		"border-inline-start", "border-inline-start-width", "border-collapse",
		"border-top-width", "border-top-style", "border-top-color",
		"border-right-width", "border-right-style", "border-right-color",
		"border-bottom-width", "border-bottom-style", "border-bottom-color",
		"border-left-width", "border-left-style", "border-left-color",
		"box-shadow", "outline", "outline-width", "outline-style", "outline-color", "outline-offset",

		// 颜色、背景与 SVG 绘制
		"color", "background", "background-color", "background-image",
		"background-position", "background-repeat", "background-size", "background-attachment", "background-clip",
		"fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin", "stroke-dasharray", "stroke-dashoffset",
		"opacity", "clip", "clip-path", "mask", "mask-composite", "filter", "backdrop-filter",
		"accent-color", "appearance", "backface-visibility", "perspective", "perspective-origin", "transform-style",

		// 文字
		"font", "font-size", "font-weight", "font-family", "font-style",
		"font-variant-numeric", "line-height", "letter-spacing", "word-spacing",
		"text-align", "text-decoration", "text-transform", "text-indent",
		"text-overflow", "text-shadow", "text-underline-offset", "text-wrap", "white-space", "word-break", "direction",
		// paint-order 与 -webkit-text-stroke 配对：描边画在填充之下，字形不被描边吃掉。
		"paint-order",
		"list-style", "caption-side", "content", "counter-increment", "counter-reset",

		// 动效、变换与交互
		"transform", "transform-origin", "translate", "scale", "rotate", "will-change",
		"transition", "transition-property", "transition-duration",
		"transition-timing-function", "transition-delay", "transition-behavior",
		"overlay",
		"animation", "animation-name", "animation-duration", "animation-delay",
		"animation-timing-function", "animation-iteration-count", "animation-direction",
		"animation-fill-mode", "animation-play-state", "animation-range", "animation-timeline",
		"cursor", "visibility", "pointer-events", "user-select", "touch-action", "resize",
		"z-index", "isolation", "scroll-behavior", "scroll-margin-top", "scroll-snap-align", "scroll-snap-stop",
		"scroll-snap-type", "scrollbar-width", "overscroll-behavior",
	} {
		safeDeclProps[p] = true
	}
}

var (
	// 厂商前缀属性：命名空间固定，值仍要过 isSafeCSSDeclValue。
	vendorPropRe = regexp.MustCompile(`^-(?:webkit|moz|ms|o)-[a-z][a-z0-9-]{1,40}$`)
	// CSS 自定义属性：只允许小写字母开头的语义名。
	customPropRe = regexp.MustCompile(`^--[a-z][a-z0-9-]{0,40}$`)

	containerCondRe = regexp.MustCompile(`^\([a-z-]{2,20} *(>=|<=|>|<|=) *[0-9.]{1,8}(px|em|rem|%|ch|vw|vh)?\)$`)
	containerNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,40}$`)
	queryPropRe     = regexp.MustCompile(`^--[a-z][a-z0-9-]{0,40}$`)
	queryValueRe    = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

	cssAtImportRe = regexp.MustCompile(`(?i)@import\b`)
)

// unsafeDeclProps 是历史上可执行脚本的属性，即使带厂商前缀也不放行。
var unsafeDeclProps = map[string]bool{
	"-moz-binding": true,
	"-ms-behavior": true,
	"behavior":     true,
}

// isSafeDeclProp 判定组件样式可声明的属性名。
func isSafeDeclProp(prop string) bool {
	if unsafeDeclProps[prop] {
		return false
	}
	return safeDeclProps[prop] || vendorPropRe.MatchString(prop) || customPropRe.MatchString(prop)
}

// isSafeCSSDeclValue 判定声明值：不允许任何能提前结束声明或规则块的字符；
// 引号、逗号、括号、冒号、斜杠与 !important 都属于合法值形态。
func isSafeCSSDeclValue(v string) bool {
	if len(v) > 500 {
		return false
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return false
		}
		switch r {
		case '{', '}', ';', '<', '>':
			return false
		}
	}
	// 资源地址策略（是否允许外链）仍归属性校验；这里只拦结构性注入。
	if cssAtImportRe.MatchString(v) {
		return false
	}
	if !cssDelimsBalanced(v) {
		return false
	}
	probe := stripCSSValueNoise(v)
	return !cssScriptProtocolRe.MatchString(probe) && !cssLegacyExecRe.MatchString(probe)
}

// cssDelimsBalanced 要求引号、方括号与圆括号成对闭合。
// 不平衡的引号会把后续声明吞进字符串，不平衡的括号会改变规则的边界；
// 合法值（字体名、rgba()、calc()、属性选择器）天然成对。
func cssDelimsBalanced(s string) bool {
	var quote rune
	square, paren := 0, 0
	for _, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
		case '[':
			square++
		case ']':
			square--
			if square < 0 {
				return false
			}
		case '(':
			paren++
		case ')':
			paren--
			if paren < 0 {
				return false
			}
		}
	}
	return quote == 0 && square == 0 && paren == 0
}

// isSafeCSSSelector 判定选择器：只拒绝能提前结束规则块或开启标签/注释的字符。
// 引号（属性选择器）、子选择器 >、伪类、组合符都合法。
func isSafeCSSSelector(sel string) bool {
	sel = strings.TrimSpace(sel)
	if sel == "" {
		return false
	}
	if strings.ContainsAny(sel, "{};<\x00") {
		return false
	}
	if strings.Contains(sel, "@") {
		// @ 只属于解析器已消费的指令（@media/@container/@global 等），
		// 出现在选择器位置意味着绕过指令解析。
		return false
	}
	if !cssDelimsBalanced(sel) {
		return false
	}
	for _, r := range sel {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func isSafeContainerCondition(cond string) bool {
	return containerCondRe.MatchString(cond)
}

func isSafeContainerName(name string) bool {
	return containerNameRe.MatchString(name)
}

func isSafeQueryProp(prop string) bool {
	return queryPropRe.MatchString(prop)
}

func isSafeQueryValue(v string) bool {
	return queryValueRe.MatchString(v)
}
