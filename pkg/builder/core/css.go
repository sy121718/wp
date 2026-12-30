package core

import (
	"fmt"
	"strings"
)

const (
	BreakpointDesktop = "desktop"
	BreakpointTablet  = "tablet"
	BreakpointMobile  = "mobile"
)

var breakpointMedia = map[string]string{
	BreakpointTablet: "@media (max-width: 1024px)",
	BreakpointMobile: "@media (max-width: 767px)",
}

type Keyframe struct {
	Name string
	CSS  string
}

var keyframesCatalog = joinKeyframes(keyframesBuiltin, keyframesAnimate)

var keyframeIndex = buildKeyframeIndex(keyframesCatalog)

func joinKeyframes(groups ...[]Keyframe) []Keyframe {
	total := 0
	for _, g := range groups {
		total += len(g)
	}
	out := make([]Keyframe, 0, total)
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

func buildKeyframeIndex(list []Keyframe) map[string]string {
	m := make(map[string]string, len(list))
	for _, k := range list {
		if _, dup := m[k.Name]; dup {
			panic("core: 重复动效词汇: " + k.Name)
		}
		m[k.Name] = k.CSS
	}
	return m
}

func CSSDecl(prop string, values ...string) string {
	parts := make([]string, 0, len(values))
	for _, v := range values {
		if v != "" {
			parts = append(parts, v)
		}
	}
	return prop + ": " + strings.Join(parts, " ")
}

// LayerOrderDecl 声明全站统一的 CSS 级联层序（由低到高）。
const LayerOrderDecl = "@layer sky-reset, sky-base, sky-plugin, sky-auto, sky-theme, sky-local;"

type layerBuckets struct {
	desktop []string
	tablet  []string
	mobile  []string
	hover   []string
	active  []string
}

func (lb *layerBuckets) isEmpty() bool {
	return len(lb.desktop) == 0 && len(lb.tablet) == 0 && len(lb.mobile) == 0 &&
		len(lb.hover) == 0 && len(lb.active) == 0
}

// Err 返回当前文档首次样式编译失败，供节点输出和缓存写入前检查。
func (b *CSSBuckets) Err() error {
	if b == nil {
		return nil
	}
	return b.compileErr
}

type CSSBuckets struct {
	compileErr error
	discard    bool
	reset      layerBuckets
	base       layerBuckets
	local      layerBuckets

	containersAuto  []string
	containersTheme []string
	containersLocal []string

	topLevel  []string
	keyframes map[string]bool

	seen map[string]bool

	// globalBaseX 记录写入 base 各断点桶哪些位置来自 @global：节点缓存回放必须
	// 用与 AddGlobal 相同的去重桶键，不能把全局规则当成普通 base 规则重复追加。
	globalBaseDesktop map[int]bool
	globalBaseTablet  map[int]bool
	globalBaseMobile  map[int]bool

	customKeyframes map[string]string
	customOrder     []string
}

func NewCSSBuckets() *CSSBuckets {
	return &CSSBuckets{}
}

func DiscardCSS() *CSSBuckets {
	return &CSSBuckets{discard: true}
}

func (b *CSSBuckets) discardCSS() bool {
	return b == nil || b.discard
}

func (b *CSSBuckets) AddKeyframes(name, css string) {
	if b.discardCSS() {
		return
	}

	if strings.HasPrefix(css, "@property") {
		for _, r := range b.topLevel {
			if r == css {
				return
			}
		}
		b.topLevel = append(b.topLevel, css)
		return
	}

	if !strings.HasPrefix(css, "@keyframes ") {
		panic("core.AddKeyframes: " + name + " 的内容必须以 \"@keyframes \" 开头；只写帧体请用 AddKeyframesDecls")
	}
	if b.customKeyframes == nil {
		b.customKeyframes = map[string]string{}
	}
	if _, ok := b.customKeyframes[name]; ok {
		return
	}
	b.customKeyframes[name] = css
	b.customOrder = append(b.customOrder, name)
}

func (b *CSSBuckets) AddKeyframesDecls(name string, frames []string) {
	if b.discardCSS() || len(frames) == 0 {
		return
	}
	var sb strings.Builder
	sb.WriteString("@keyframes " + name + " {\n")
	for _, f := range frames {
		sb.WriteString("  " + f + "\n")
	}
	sb.WriteString("}")
	b.AddKeyframes(name, sb.String())
}

func (b *CSSBuckets) AddPropertyDecls(name string, decls []string) {
	if b.discardCSS() || len(decls) == 0 {
		return
	}
	var sb strings.Builder
	sb.WriteString("@property " + name + " {\n")
	for _, d := range decls {
		sb.WriteString("  " + d + "\n")
	}
	sb.WriteString("}")
	b.AddKeyframes(name, sb.String())
}

func (b *CSSBuckets) Add(breakpoint, selector string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addToLayer(&b.base, "", breakpoint, selector, decls)
}

// AddReset 把全站基础重置规则写进最低优先级的 @layer sky-reset。
func (b *CSSBuckets) AddReset(breakpoint, selector string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addToLayer(&b.reset, "reset\x00", breakpoint, selector, decls)
}

// AddLocal 把节点级显式覆写规则写进最高优先级的 @layer sky-local。
func (b *CSSBuckets) AddLocal(breakpoint, selector string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addToLayer(&b.local, "local\x00", breakpoint, selector, decls)
}

// addLocalViewportOnly 用于独立设备开关；不让桌面或平板隐藏沿默认样式向小屏继承。
// 平板仍留在原 tablet 桶中，以保持与同节点断点 display 声明的先后顺序及缓存回放。
func (b *CSSBuckets) addLocalViewportOnly(breakpoint, selector string, decls []string) {
	if b.discardCSS() {
		return
	}
	var condition, kind string
	switch breakpoint {
	case BreakpointDesktop:
		condition, kind = "(width > 1024px)", CSSKindLocalDesktop
	case BreakpointTablet:
		condition, kind = "(width > 767px)", CSSKindLocalTablet
	default:
		b.AddLocal(breakpoint, selector, decls)
		return
	}
	filtered := filterNonEmpty(decls)
	if len(filtered) == 0 {
		return
	}
	rule := "@media " + condition + " {\n" + selector + " {\n" + indentDecl(filtered) + "}\n}"
	b.AddRule(CSSRule{Kind: kind, Rule: rule})
}

func (b *CSSBuckets) addToLayer(lb *layerBuckets, prefix, breakpoint, selector string, decls []string) {
	if b.discardCSS() {
		return
	}

	if breakpoint != BreakpointDesktop && strings.HasPrefix(selector, "@keyframes ") {
		panic("core: @keyframes 只能加入桌面桶: " + selector)
	}
	filtered := filterNonEmpty(decls)
	if len(filtered) == 0 {
		return
	}
	rule := selector + " {\n" + indentDecl(filtered) + "}"
	if b.seenRule(prefix+breakpoint, rule) {
		return
	}
	switch breakpoint {
	case BreakpointDesktop:
		lb.desktop = append(lb.desktop, rule)
	case BreakpointTablet:
		lb.tablet = append(lb.tablet, rule)
	case BreakpointMobile:
		lb.mobile = append(lb.mobile, rule)
	}
}

// AddGlobal 登记无作用域（@global）规则：用独立去重键按断点保留第一份，
// 但仍在原位置输出，保证与同组件其他规则的层叠先后不变。
func (b *CSSBuckets) AddGlobal(breakpoint, selector string, decls []string) {
	if b.discardCSS() {
		return
	}
	filtered := filterNonEmpty(decls)
	if len(filtered) == 0 {
		return
	}
	rule := selector + " {\n" + indentDecl(filtered) + "}"
	if b.seenRule("global\x00"+breakpoint, rule) {
		return
	}
	switch breakpoint {
	case BreakpointTablet:
		b.markGlobalBase(&b.globalBaseTablet, len(b.base.tablet))
		b.base.tablet = append(b.base.tablet, rule)
	case BreakpointMobile:
		b.markGlobalBase(&b.globalBaseMobile, len(b.base.mobile))
		b.base.mobile = append(b.base.mobile, rule)
	default:
		b.markGlobalBase(&b.globalBaseDesktop, len(b.base.desktop))
		b.base.desktop = append(b.base.desktop, rule)
	}
}

func (b *CSSBuckets) markGlobalBase(indexes *map[int]bool, idx int) {
	if *indexes == nil {
		*indexes = map[int]bool{}
	}
	(*indexes)[idx] = true
}

func filterNonEmpty(decls []string) []string {
	filtered := make([]string, 0, len(decls))
	for _, d := range decls {
		if d != "" {
			filtered = append(filtered, d)
		}
	}
	return filtered
}

// AddStartingStyle 添加顶层 @starting-style 规则，用于承载 display:none / Top-Layer 元素首帧进场样式。
func (b *CSSBuckets) AddStartingStyle(sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addStartingStyleToLayer(&b.base, "", sel, decls)
}

// AddLocalStartingStyle 把节点级 @starting-style 覆写写进 @layer sky-local。
func (b *CSSBuckets) AddLocalStartingStyle(sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addStartingStyleToLayer(&b.local, "local\x00", sel, decls)
}

func (b *CSSBuckets) addStartingStyleToLayer(lb *layerBuckets, prefix, sel string, decls []string) {
	filtered := filterNonEmpty(decls)
	if len(filtered) == 0 {
		return
	}
	rule := sel + " {\n" + indentDecl(filtered) + "}"
	wrapped := "@starting-style {\n" + rule + "\n}"
	if b.seenRule(prefix+BreakpointDesktop, wrapped) {
		return
	}
	lb.desktop = append(lb.desktop, wrapped)
}

func (b *CSSBuckets) AddHover(sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addHoverToLayer(&b.base, "", sel, decls)
}

// AddLocalHover 把节点级悬停覆写写进 @layer sky-local。
func (b *CSSBuckets) AddLocalHover(sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addHoverToLayer(&b.local, "local\x00", sel, decls)
}

func (b *CSSBuckets) addHoverToLayer(lb *layerBuckets, prefix, sel string, decls []string) {
	filtered := filterNonEmpty(decls)
	if len(filtered) == 0 {
		return
	}
	rule := sel + " {\n" + indentDecl(filtered) + "\n}"
	wrapped := "@media (hover: hover) {\n  " + rule + "\n}"
	if b.seenRule(prefix+"hover", wrapped) {
		return
	}
	lb.hover = append(lb.hover, wrapped)
}

func (b *CSSBuckets) AddHoverNone(sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addHoverNoneToLayer(&b.base, "", sel, decls)
}

// AddLocalHoverNone 把节点级触屏无悬停等价规则写进 @layer sky-local。
func (b *CSSBuckets) AddLocalHoverNone(sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addHoverNoneToLayer(&b.local, "local\x00", sel, decls)
}

func (b *CSSBuckets) addHoverNoneToLayer(lb *layerBuckets, prefix, sel string, decls []string) {
	filtered := filterNonEmpty(decls)
	if len(filtered) == 0 {
		return
	}
	rule := sel + " {\n" + indentDecl(filtered) + "\n}"
	wrapped := "@media (hover: none) {\n  " + rule + "\n}"
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	key := prefix + "hovernone" + wrapped
	if b.seen[key] {
		return
	}
	b.seen[key] = true
	lb.hover = append(lb.hover, wrapped)
}

func (b *CSSBuckets) AddActive(sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addActiveToLayer(&b.base, "", sel, decls)
}

// AddLocalActive 把节点级按压覆写写进 @layer sky-local。
func (b *CSSBuckets) AddLocalActive(sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addActiveToLayer(&b.local, "local\x00", sel, decls)
}

func (b *CSSBuckets) addActiveToLayer(lb *layerBuckets, prefix, sel string, decls []string) {
	filtered := filterNonEmpty(decls)
	if len(filtered) == 0 {
		return
	}
	rule := sel + " {\n" + indentDecl(filtered) + "\n}"
	if b.seenRule(prefix+"active", rule) {
		return
	}
	lb.active = append(lb.active, rule)
}

func (b *CSSBuckets) AddContainer(condition, sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	filtered := make([]string, 0, len(decls))
	for _, d := range decls {
		if d != "" {
			filtered = append(filtered, d)
		}
	}
	if len(filtered) == 0 {
		return
	}
	rule := sel + " {\n" + indentDecl(filtered) + "\n}"
	wrapped := "@container " + condition + " {\n  " + rule + "\n}"
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	key := "container\x00" + wrapped
	if b.seen[key] {
		return
	}
	b.seen[key] = true
	b.containersAuto = append(b.containersAuto, wrapped)
}

func (b *CSSBuckets) AddThemeQuery(containerName, prop, value, sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addQuery(&b.containersTheme, containerName, prop, value, sel, decls)
}

func (b *CSSBuckets) addQuery(bucket *[]string, containerName, prop, value, sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	filtered := make([]string, 0, len(decls))
	for _, d := range decls {
		if d != "" {
			filtered = append(filtered, d)
		}
	}
	if len(filtered) == 0 {
		return
	}
	condition := containerName + " style(" + prop + ": " + value + ")"
	rule := sel + " {\n" + indentDecl(filtered) + "\n}"
	wrapped := "@container " + condition + " {\n  " + rule + "\n}"
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	key := "query\x00" + wrapped
	if b.seen[key] {
		return
	}
	b.seen[key] = true
	*bucket = append(*bucket, wrapped)
}

// ContainerQueryCSS 输出容器查询层；不支持容器查询的浏览器由外层
// @supports 守卫整段跳过，基准样式仍由 String 输出生效。
func (b *CSSBuckets) ContainerQueryCSS() string {
	if b.discardCSS() {
		return ""
	}
	var parts []string
	for _, g := range []struct {
		layer string
		rules []string
	}{
		{"sky-auto", b.containersAuto},
		{"sky-theme", b.containersTheme},
		{"sky-local", b.containersLocal},
	} {
		if len(g.rules) > 0 {
			parts = append(parts, "@layer "+g.layer+" {\n"+strings.Join(mergeScopeSiblings(g.rules), "\n")+"\n}")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "@supports (container-type: inline-size) {\n" + strings.Join(parts, "\n\n") + "\n}"
}

func (b *CSSBuckets) TopLevelCSS() string {
	if b.discardCSS() {
		return ""
	}
	return strings.Join(b.topLevel, "\n")
}

func (b *CSSBuckets) AddStyleQuery(containerName, prop, value, sel string, decls []string) {
	if b.discardCSS() {
		return
	}
	b.addQuery(&b.containersLocal, containerName, prop, value, sel, decls)
}

func (b *CSSBuckets) NeedKeyframes(name string) {
	if b.discardCSS() {
		return
	}
	if b.keyframes == nil {
		b.keyframes = map[string]bool{}
	}
	b.keyframes[name] = true
}

// RequiredKeyframes 返回本桶请求的内置动效名。按词汇表顺序封存，回放时仍由页面统一去重。
func (b *CSSBuckets) RequiredKeyframes() []string {
	if b == nil || len(b.keyframes) == 0 {
		return nil
	}
	out := make([]string, 0, len(b.keyframes))
	for _, k := range keyframesCatalog {
		if b.keyframes[k.Name] {
			out = append(out, k.Name)
		}
	}
	return out
}

func renderLayerBuckets(keyframes []string, lb layerBuckets) string {
	parts := make([]string, 0, len(keyframes)+len(lb.desktop)+len(lb.tablet)+len(lb.mobile)+2)
	parts = append(parts, keyframes...)
	parts = append(parts, mergeScopeSiblings(lb.desktop)...)
	if len(lb.tablet) > 0 {
		parts = append(parts, fmt.Sprintf("%s {\n%s\n}", breakpointMedia[BreakpointTablet], strings.Join(mergeScopeSiblings(lb.tablet), "\n")))
	}
	if len(lb.mobile) > 0 {
		parts = append(parts, fmt.Sprintf("%s {\n%s\n}", breakpointMedia[BreakpointMobile], strings.Join(mergeScopeSiblings(lb.mobile), "\n")))
	}
	if len(lb.hover) > 0 {
		parts = append(parts, strings.Join(mergeScopeSiblings(lb.hover), "\n"))
	}
	if len(lb.active) > 0 {
		parts = append(parts, strings.Join(mergeScopeSiblings(lb.active), "\n"))
	}
	return strings.Join(parts, "\n\n")
}

func (b *CSSBuckets) baseKeyframes() []string {
	var out []string
	for _, k := range keyframesCatalog {
		if b.keyframes[k.Name] {
			out = append(out, k.CSS)
		}
	}
	for _, name := range b.customOrder {
		out = append(out, b.customKeyframes[name])
	}
	return out
}

// ResetCSS 输出 sky-reset 层的规则体（不含 @layer 包壳）。
func (b *CSSBuckets) ResetCSS() string {
	if b.discardCSS() {
		return ""
	}
	return renderLayerBuckets(nil, b.reset)
}

// BaseCSS 输出组件基础规则体（含关键帧，不含 @layer 包壳）。
func (b *CSSBuckets) BaseCSS() string {
	if b.discardCSS() {
		return ""
	}
	return renderLayerBuckets(b.baseKeyframes(), b.base)
}

// LocalCSS 输出节点级覆写规则体（不含 @layer 包壳）。
func (b *CSSBuckets) LocalCSS() string {
	if b.discardCSS() {
		return ""
	}
	return renderLayerBuckets(nil, b.local)
}

func (b *CSSBuckets) String() string {
	if b.discardCSS() {
		return ""
	}
	var parts []string
	for _, s := range []string{b.ResetCSS(), b.BaseCSS(), b.LocalCSS()} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

// LayeredCSS 输出完整分层样式表（供整页编译产出与多端守卫使用）。
func (b *CSSBuckets) LayeredCSS() string {
	if b.discardCSS() {
		return ""
	}
	parts := []string{LayerOrderDecl}
	if reset := b.ResetCSS(); reset != "" {
		parts = append(parts, "@layer sky-reset {\n"+reset+"\n}")
	}
	if base := b.BaseCSS(); base != "" {
		parts = append(parts, "@layer sky-base {\n"+base+"\n}")
	}
	if cq := b.ContainerQueryCSS(); cq != "" {
		parts = append(parts, cq)
	}
	if local := b.LocalCSS(); local != "" {
		parts = append(parts, "@layer sky-local {\n"+local+"\n}")
	}
	if tl := b.TopLevelCSS(); tl != "" {
		parts = append(parts, tl)
	}
	return strings.Join(parts, "\n\n")
}

func NodeClass(id string) string {
	return "sky-c-" + id
}

func indentDecl(decls []string) string {
	var sb strings.Builder
	for _, d := range decls {
		sb.WriteString("  ")
		sb.WriteString(d)
		sb.WriteString(";\n")
	}
	return sb.String()
}

type layerMark struct {
	desktop, tablet, mobile, hover, active int
}

// CSSMark 是 CSSBuckets 的插入位置（节点级副作用截取的起点）。
type CSSMark struct {
	reset, base, local             layerMark
	contAuto, contTheme, contLocal int
	topLevel                       int
	custom                         int
}

// CSSRule 是一条可回放的样式事实。
//
// Kind 决定回放落到哪个桶；Rule 是已经排版好的规则文本（与最终输出一致），
// 回放时不再重新格式化，避免「缓存命中改变了字节」。
type CSSRule struct {
	Kind string
	Name string
	Rule string
}

// CSS 规则种类（回放时按它选择目标桶）。
const (
	CSSKindResetDesktop   = "reset-desktop"
	CSSKindResetTablet    = "reset-tablet"
	CSSKindResetMobile    = "reset-mobile"
	CSSKindDesktop        = "desktop"
	CSSKindTablet         = "tablet"
	CSSKindMobile         = "mobile"
	CSSKindGlobalDesktop  = "global-desktop"
	CSSKindGlobalTablet   = "global-tablet"
	CSSKindGlobalMobile   = "global-mobile"
	CSSKindHover          = "hover"
	CSSKindActive         = "active"
	CSSKindLocalDesktop   = "local-desktop"
	CSSKindLocalTablet    = "local-tablet"
	CSSKindLocalMobile    = "local-mobile"
	CSSKindLocalHover     = "local-hover"
	CSSKindLocalActive    = "local-active"
	CSSKindContainerAuto  = "container-auto"
	CSSKindContainerTheme = "container-theme"
	CSSKindContainerLocal = "container-local"
	CSSKindTopLevel       = "top-level"
	CSSKindKeyframes      = "keyframes"
)

func markLayer(lb layerBuckets) layerMark {
	return layerMark{
		desktop: len(lb.desktop), tablet: len(lb.tablet), mobile: len(lb.mobile),
		hover: len(lb.hover), active: len(lb.active),
	}
}

// Mark 返回当前插入位置。
func (b *CSSBuckets) Mark() CSSMark {
	if b == nil {
		return CSSMark{}
	}
	return CSSMark{
		reset: markLayer(b.reset), base: markLayer(b.base), local: markLayer(b.local),
		contAuto: len(b.containersAuto), contTheme: len(b.containersTheme), contLocal: len(b.containersLocal),
		topLevel: len(b.topLevel), custom: len(b.customOrder),
	}
}

// RulesSince 返回 mark 之后新增的样式事实，按登记顺序（桶内顺序）。
func (b *CSSBuckets) RulesSince(mark CSSMark) []CSSRule {
	if b == nil {
		return nil
	}
	out := make([]CSSRule, 0, 16)
	appendRules := func(kind string, items []string, from int) {
		if from < 0 || from >= len(items) {
			return
		}
		for _, rule := range items[from:] {
			out = append(out, CSSRule{Kind: kind, Rule: rule})
		}
	}
	appendRules(CSSKindResetDesktop, b.reset.desktop, mark.reset.desktop)
	appendRules(CSSKindResetTablet, b.reset.tablet, mark.reset.tablet)
	appendRules(CSSKindResetMobile, b.reset.mobile, mark.reset.mobile)
	appendBaseRules := func(items []string, from int, globals map[int]bool, normalKind, globalKind string) {
		if from < 0 || from >= len(items) {
			return
		}
		for i := from; i < len(items); i++ {
			kind := normalKind
			if globals[i] {
				kind = globalKind
			}
			out = append(out, CSSRule{Kind: kind, Rule: items[i]})
		}
	}
	appendBaseRules(b.base.desktop, mark.base.desktop, b.globalBaseDesktop, CSSKindDesktop, CSSKindGlobalDesktop)
	appendBaseRules(b.base.tablet, mark.base.tablet, b.globalBaseTablet, CSSKindTablet, CSSKindGlobalTablet)
	appendBaseRules(b.base.mobile, mark.base.mobile, b.globalBaseMobile, CSSKindMobile, CSSKindGlobalMobile)
	appendRules(CSSKindHover, b.base.hover, mark.base.hover)
	appendRules(CSSKindActive, b.base.active, mark.base.active)
	appendRules(CSSKindLocalDesktop, b.local.desktop, mark.local.desktop)
	appendRules(CSSKindLocalTablet, b.local.tablet, mark.local.tablet)
	appendRules(CSSKindLocalMobile, b.local.mobile, mark.local.mobile)
	appendRules(CSSKindLocalHover, b.local.hover, mark.local.hover)
	appendRules(CSSKindLocalActive, b.local.active, mark.local.active)
	appendRules(CSSKindContainerAuto, b.containersAuto, mark.contAuto)
	appendRules(CSSKindContainerTheme, b.containersTheme, mark.contTheme)
	appendRules(CSSKindContainerLocal, b.containersLocal, mark.contLocal)
	appendRules(CSSKindTopLevel, b.topLevel, mark.topLevel)
	if mark.custom >= 0 && mark.custom < len(b.customOrder) {
		for _, name := range b.customOrder[mark.custom:] {
			out = append(out, CSSRule{Kind: CSSKindKeyframes, Name: name, Rule: b.customKeyframes[name]})
		}
	}
	return out
}

// AddRule 回放一条样式事实，返回是否真的写入（去重/空规则时为 false）。
//
// 回放走与渲染期同一条去重路径：seen 里已有的规则不会再进桶，
// 因此命中缓存不会让同一规则出现两次。
func (b *CSSBuckets) AddRule(rule CSSRule) bool {
	if b.discardCSS() || rule.Rule == "" {
		return false
	}
	appendUnique := func(dst *[]string, keys ...string) bool {
		if b.seenAny(keys...) {
			return false
		}
		*dst = append(*dst, rule.Rule)
		return true
	}
	switch rule.Kind {
	case CSSKindTopLevel:
		for _, r := range b.topLevel {
			if r == rule.Rule {
				return false
			}
		}
		b.topLevel = append(b.topLevel, rule.Rule)
		return true
	case CSSKindKeyframes:
		if rule.Name == "" {
			return false
		}
		if _, ok := b.customKeyframes[rule.Name]; ok {
			return false
		}
		if b.customKeyframes == nil {
			b.customKeyframes = map[string]string{}
		}
		b.customKeyframes[rule.Name] = rule.Rule
		b.customOrder = append(b.customOrder, rule.Name)
		return true
	case CSSKindResetDesktop:
		return appendUnique(&b.reset.desktop, "reset\x00"+BreakpointDesktop+"\x00"+rule.Rule)
	case CSSKindResetTablet:
		return appendUnique(&b.reset.tablet, "reset\x00"+BreakpointTablet+"\x00"+rule.Rule)
	case CSSKindResetMobile:
		return appendUnique(&b.reset.mobile, "reset\x00"+BreakpointMobile+"\x00"+rule.Rule)
	case CSSKindHover:
		return appendUnique(&b.base.hover, "hover\x00"+rule.Rule, "hovernone"+rule.Rule)
	case CSSKindActive:
		return appendUnique(&b.base.active, "active\x00"+rule.Rule)
	case CSSKindLocalHover:
		return appendUnique(&b.local.hover, "local\x00hover\x00"+rule.Rule, "local\x00hovernone"+rule.Rule)
	case CSSKindLocalActive:
		return appendUnique(&b.local.active, "local\x00active\x00"+rule.Rule)
	case CSSKindLocalTablet:
		return appendUnique(&b.local.tablet, "local\x00"+BreakpointTablet+"\x00"+rule.Rule)
	case CSSKindLocalMobile:
		return appendUnique(&b.local.mobile, "local\x00"+BreakpointMobile+"\x00"+rule.Rule)
	case CSSKindLocalDesktop:
		return appendUnique(&b.local.desktop, "local\x00"+BreakpointDesktop+"\x00"+rule.Rule)
	case CSSKindContainerAuto:
		return appendUnique(&b.containersAuto, "container\x00"+rule.Rule)
	case CSSKindContainerTheme:
		return appendUnique(&b.containersTheme, "query\x00"+rule.Rule)
	case CSSKindContainerLocal:
		return appendUnique(&b.containersLocal, "query\x00"+rule.Rule)
	case CSSKindTablet:
		return appendUnique(&b.base.tablet, BreakpointTablet+"\x00"+rule.Rule)
	case CSSKindMobile:
		return appendUnique(&b.base.mobile, BreakpointMobile+"\x00"+rule.Rule)
	case CSSKindGlobalDesktop:
		if b.seenAny("global\x00" + BreakpointDesktop + "\x00" + rule.Rule) {
			return false
		}
		b.markGlobalBase(&b.globalBaseDesktop, len(b.base.desktop))
		b.base.desktop = append(b.base.desktop, rule.Rule)
		return true
	case CSSKindGlobalTablet:
		if b.seenAny("global\x00" + BreakpointTablet + "\x00" + rule.Rule) {
			return false
		}
		b.markGlobalBase(&b.globalBaseTablet, len(b.base.tablet))
		b.base.tablet = append(b.base.tablet, rule.Rule)
		return true
	case CSSKindGlobalMobile:
		if b.seenAny("global\x00" + BreakpointMobile + "\x00" + rule.Rule) {
			return false
		}
		b.markGlobalBase(&b.globalBaseMobile, len(b.base.mobile))
		b.base.mobile = append(b.base.mobile, rule.Rule)
		return true
	default:
		return appendUnique(&b.base.desktop, BreakpointDesktop+"\x00"+rule.Rule)
	}
}

// seenRule 与 Add/AddHover 共用同一张 seen 表，保证去重语义一致。
func (b *CSSBuckets) seenRule(bucket, rule string) bool {
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	key := bucket + "\x00" + rule
	if b.seen[key] {
		return true
	}
	b.seen[key] = true
	return false
}

// seenAny 按渲染期实际使用的 key 格式判重，并在未命中时登记所有等价键。
//
// hover 与 hovernone 写的是两种不同 key（AddHover / AddHoverNone），
// 主题与局部样式查询共用 query 键，尺寸查询单独使用 container 键，否则同一条
// 规则会被回放两次。
func (b *CSSBuckets) seenAny(keys ...string) bool {
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	for _, key := range keys {
		if b.seen[key] {
			return true
		}
	}
	for _, key := range keys {
		b.seen[key] = true
	}
	return false
}

// RenderRules 把一组 CSSRule 还原成带 @layer 语义的 CSS 文本（画布节点级样式用）。
//
// 与 CSSBuckets.LayeredCSS 的分层与分组口径保持一致：reset / base / local 各回
// 对应 @layer、容器规则回到 @supports + @layer、@property 回顶层，保证编辑器
// 画布局部样式与发布态拥有完全相同的级联优先级。
func RenderRules(rules []CSSRule) string {
	if len(rules) == 0 {
		return ""
	}
	var reset, base, local layerBuckets
	var keyframes []string
	containers := map[string][]string{}
	var topLevel []string
	for _, rule := range rules {
		switch rule.Kind {
		case CSSKindResetDesktop:
			reset.desktop = append(reset.desktop, rule.Rule)
		case CSSKindResetTablet:
			reset.tablet = append(reset.tablet, rule.Rule)
		case CSSKindResetMobile:
			reset.mobile = append(reset.mobile, rule.Rule)
		case CSSKindDesktop:
			base.desktop = append(base.desktop, rule.Rule)
		case CSSKindTablet:
			base.tablet = append(base.tablet, rule.Rule)
		case CSSKindMobile:
			base.mobile = append(base.mobile, rule.Rule)
		case CSSKindGlobalDesktop:
			base.desktop = append(base.desktop, rule.Rule)
		case CSSKindGlobalTablet:
			base.tablet = append(base.tablet, rule.Rule)
		case CSSKindGlobalMobile:
			base.mobile = append(base.mobile, rule.Rule)
		case CSSKindHover:
			base.hover = append(base.hover, rule.Rule)
		case CSSKindActive:
			base.active = append(base.active, rule.Rule)
		case CSSKindLocalDesktop:
			local.desktop = append(local.desktop, rule.Rule)
		case CSSKindLocalTablet:
			local.tablet = append(local.tablet, rule.Rule)
		case CSSKindLocalMobile:
			local.mobile = append(local.mobile, rule.Rule)
		case CSSKindLocalHover:
			local.hover = append(local.hover, rule.Rule)
		case CSSKindLocalActive:
			local.active = append(local.active, rule.Rule)
		case CSSKindContainerAuto, CSSKindContainerTheme, CSSKindContainerLocal:
			containers[rule.Kind] = append(containers[rule.Kind], rule.Rule)
		case CSSKindTopLevel:
			topLevel = append(topLevel, rule.Rule)
		case CSSKindKeyframes:
			keyframes = append(keyframes, rule.Rule)
		default:
			base.desktop = append(base.desktop, rule.Rule)
		}
	}

	parts := make([]string, 0, 5)
	if !reset.isEmpty() {
		parts = append(parts, "@layer sky-reset {\n"+renderLayerBuckets(nil, reset)+"\n}")
	}
	if len(keyframes) > 0 || !base.isEmpty() {
		parts = append(parts, "@layer sky-base {\n"+renderLayerBuckets(keyframes, base)+"\n}")
	}
	if layerCSS := renderContainerLayers(containers); layerCSS != "" {
		parts = append(parts, layerCSS)
	}
	if !local.isEmpty() {
		parts = append(parts, "@layer sky-local {\n"+renderLayerBuckets(nil, local)+"\n}")
	}
	parts = append(parts, topLevel...)
	return strings.Join(parts, "\n\n")
}

// renderContainerLayers 按 sky-auto / sky-theme / sky-local 三层包回容器查询。
func renderContainerLayers(containers map[string][]string) string {
	if len(containers) == 0 {
		return ""
	}
	var parts []string
	for _, g := range []struct {
		kind  string
		layer string
	}{
		{CSSKindContainerAuto, "sky-auto"},
		{CSSKindContainerTheme, "sky-theme"},
		{CSSKindContainerLocal, "sky-local"},
	} {
		rules := containers[g.kind]
		if len(rules) > 0 {
			parts = append(parts, "@layer "+g.layer+" {\n"+strings.Join(mergeScopeSiblings(rules), "\n")+"\n}")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "@supports (container-type: inline-size) {\n" + strings.Join(parts, "\n\n") + "\n}"
}
