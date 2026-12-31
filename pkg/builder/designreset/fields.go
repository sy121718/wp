package designreset

import "strings"

// 白名单只列可回落到主题的表现属性。布局引擎、行列、可见性、锚点、媒体、
// 字体资源、数据源、导航、动作和工作流都不属于可清洗值。
type rule struct {
	group   string
	descend bool
}
type fieldRules map[string]rule

func (r fieldRules) add(group, prefix, fields string) {
	for _, field := range strings.Fields(fields) {
		path := prefix + field
		r[path] = rule{group: group, descend: r[path].descend}
		for {
			slash := strings.LastIndexByte(path, '/')
			if slash < 0 {
				break
			}
			path = path[:slash]
			r[path] = rule{group: r[path].group, descend: true}
		}
	}
}

// 桌面值是各属性基线，平板、手机独立覆盖必须显式勾选响应式分组。
func (r fieldRules) responsive(group, prefix, fields string) {
	r.add(group, prefix, fields)
	for _, field := range strings.Fields(fields) {
		r.add(group, prefix+field+"/", "desktop")
		r.add("responsive", prefix+field+"/", "tablet mobile")
	}
}

var pageFields = func() fieldRules {
	r := fieldRules{}
	r.add("colors", "base/", "backgroundColor")
	r.add("spacing", "layout/", "safePadding/desktop")
	r.add("responsive", "layout/", "safePadding/tablet safePadding/mobile")
	for _, t := range []string{"theme/", "themeOverride/"} {
		for _, prefix := range []string{"colors/", "colors/dark/"} {
			r.add("colors", t+prefix, "primary secondary accent success warning danger text heading background surface border colorSchemeMode")
		}
		r.add("typography", t+"typography/", "heading/color heading/fontWeight heading/fontSize heading/spacing heading/fontFamily body/color body/fontSize body/lineHeight body/fontFamily link/color link/hoverColor link/underline scale accent")
		r.add("buttons", t+"button/", "background color radius fontWeight paddingY paddingX hoverBackground hoverColor borderWidth borderStyle borderColor shadow")
		r.add("effects", t+"surface/", "radius borderWidth borderColor shadow density")
		r.add("entrance", t+"motion/", "profile defaultEntrance")
		r.add("interaction", t+"motion/", "defaultHover defaultActive transitionDuration easing viewTransitions viewTransitionStyle")
		r.add("scroll", t+"motion/", "scrollRevealDefault scrollProgress")
	}
	return r
}()

var commonFields = func() fieldRules {
	r := fieldRules{}
	const a = "advanced/"
	r.responsive("colors", a, "color backgroundColor overlay")
	r.add("colors", a, "textGradient")
	r.responsive("typography", a, "fontSize lineHeight fontWeight")
	r.add("typography", a, "fontFamily letterSpacing")
	r.add("effects", a, "surface shadow shadowX shadowY shadowBlur shadowSpread shadowColor border/side border/width border/style border/color border/gradient border/flow hueRotate opacity")
	r.responsive("effects", a, "radius")
	r.responsive("spacing", a, "width height minWidth maxWidth minHeight maxHeight aspectRatio margin padding")
	for _, device := range []string{"desktop", "tablet", "mobile"} {
		edges, corners := "spacing", "effects"
		if device != "desktop" {
			edges, corners = "responsive", "responsive"
		}
		for _, name := range []string{"margin", "padding"} {
			r.add(edges, a+name+"/"+device+"/", "top bottom left right")
		}
		r.add(corners, a+"radius/"+device+"/", "topLeft topRight bottomLeft bottomRight")
	}
	r.responsive("layout", a, "alignSelf position offsetXDir offsetX offsetYDir offsetY order")
	r.add("layout", a, "rotate zIndex flexGrow interaction/sticky interaction/stickyTop")
	r.add("css", a, "customCss tabletCss mobileCss")
	r.add("entrance", a+"interaction/", "entrance entranceDelay entranceDuration entranceEasing animationTracks tracksDisabled")
	r.add("interaction", a+"interaction/", "hoverEffect hoverTint activeEffect pointerEffect loopEffect hoverLift defaultsOff")
	r.add("scroll", a+"interaction/", "scrollReveal scrollStory")
	return r
}()

var componentFields = func() map[string]fieldRules {
	rules := map[string]fieldRules{}
	for _, kind := range []string{"button", "heading", "text", "nav", "container", "image"} {
		rules["core."+kind] = fieldRules{}
	}
	button := rules["core.button"]
	button.add("buttons", "", "palette size variant hoverBorderColor hoverShadow hoverBg hoverColor transform")
	button.add("interaction", "", "icon/hoverShift pressEffect hoverRotate hoverTranslateX hoverTranslateY hoverScale hoverSkewX hoverSkewY transitionDuration transitionEasing transitionDelay")
	heading := rules["core.heading"]
	heading.add("colors", "", "subtitleColor highlightColor decor/decorationColor")
	heading.add("typography", "", "subtitleFontSize subtitleFontWeight transform decor/decoration")
	heading.add("entrance", "", "textAnim textAnimEffect textAnimDelay clipReveal")
	heading.add("effects", "", "textShadowX textShadowY textShadowBlur textShadowColor textStrokeWidth highlightRadius")
	heading.add("spacing", "", "subtitleSpacing highlightPadding")
	text := rules["core.text"]
	text.add("colors", "", "linkColor")
	text.add("spacing", "", "paragraphSpacing")
	nav := rules["core.nav"]
	nav.responsive("colors", "", "color hoverColor activeColor submenuBg ctaBg")
	nav.responsive("typography", "", "fontSize fontWeight")
	nav.responsive("spacing", "", "gap itemPadding")
	container := rules["core.container"]
	container.add("colors", "styleEx/", "backgroundHover overlay shapeColor")
	container.responsive("colors", "visual/", "bgGradient pattern patternColor")
	container.add("scroll", "styleEx/", "reveal scrollDepth")
	container.add("interaction", "styleEx/", "spotlight")
	container.responsive("spacing", "layout/", "flex/gap grid/columnGap grid/rowGap")
	image := rules["core.image"]
	image.responsive("effects", "", "borderRadius")
	image.add("interaction", "hover/", "scale restoreColor duration")
	return rules
}()

func classify(kind, path string) (string, bool) {
	var f rule
	if kind == "" {
		f = pageFields[path]
	} else if strings.HasPrefix(path, "advanced") {
		f = commonFields[path]
	} else {
		f = componentFields[kind][path]
	}
	return f.group, f.descend
}
