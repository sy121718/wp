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

type CSSBuckets struct {
	discard bool
	desktop []string
	tablet  []string
	mobile  []string
	hover   []string
	active  []string

	containersAuto  []string
	containersTheme []string
	containersLocal []string

	topLevel  []string
	keyframes map[string]bool

	seen map[string]bool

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
	return b != nil && b.discard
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

	if breakpoint != BreakpointDesktop && strings.HasPrefix(selector, "@keyframes ") {
		panic("core: @keyframes 只能加入桌面桶: " + selector)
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
	rule := selector + " {\n" + indentDecl(filtered) + "}"
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	key := breakpoint + "\x00" + rule
	if b.seen[key] {
		return
	}
	b.seen[key] = true
	switch breakpoint {
	case BreakpointDesktop:
		b.desktop = append(b.desktop, rule)
	case BreakpointTablet:
		b.tablet = append(b.tablet, rule)
	case BreakpointMobile:
		b.mobile = append(b.mobile, rule)
	}
}

// AddStartingStyle 添加顶层 @starting-style 规则，用于承载 display:none / Top-Layer 元素首帧进场样式。
func (b *CSSBuckets) AddStartingStyle(sel string, decls []string) {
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
	rule := sel + " {\n" + indentDecl(filtered) + "}"
	wrapped := "@starting-style {\n" + rule + "\n}"
	if b.seenRule(BreakpointDesktop, wrapped) {
		return
	}
	b.desktop = append(b.desktop, wrapped)
}

func (b *CSSBuckets) AddHover(sel string, decls []string) {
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
	wrapped := "@media (hover: hover) {\n  " + rule + "\n}"
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	key := "hover\x00" + wrapped
	if b.seen[key] {
		return
	}
	b.seen[key] = true
	b.hover = append(b.hover, wrapped)
}

func (b *CSSBuckets) AddHoverNone(sel string, decls []string) {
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
	wrapped := "@media (hover: none) {\n  " + rule + "\n}"
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	key := "hovernone" + wrapped
	if b.seen[key] {
		return
	}
	b.seen[key] = true
	b.hover = append(b.hover, wrapped)
}

func (b *CSSBuckets) AddActive(sel string, decls []string) {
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
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	key := "active\x00" + rule
	if b.seen[key] {
		return
	}
	b.seen[key] = true
	b.active = append(b.active, rule)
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

func (b *CSSBuckets) String() string {
	if b.discardCSS() {
		return ""
	}
	parts := make([]string, 0, len(b.desktop)+len(b.tablet)+len(b.mobile)+2)
	for _, k := range keyframesCatalog {
		if b.keyframes[k.Name] {
			parts = append(parts, k.CSS)
		}
	}
	for _, name := range b.customOrder {
		parts = append(parts, b.customKeyframes[name])
	}

	parts = append(parts, mergeScopeSiblings(b.desktop)...)
	if len(b.tablet) > 0 {
		parts = append(parts, fmt.Sprintf("%s {\n%s\n}", breakpointMedia[BreakpointTablet], strings.Join(mergeScopeSiblings(b.tablet), "\n")))
	}
	if len(b.mobile) > 0 {
		parts = append(parts, fmt.Sprintf("%s {\n%s\n}", breakpointMedia[BreakpointMobile], strings.Join(mergeScopeSiblings(b.mobile), "\n")))
	}

	if len(b.hover) > 0 {
		parts = append(parts, strings.Join(mergeScopeSiblings(b.hover), "\n"))
	}

	if len(b.active) > 0 {
		parts = append(parts, strings.Join(mergeScopeSiblings(b.active), "\n"))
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

// CSSMark 是 CSSBuckets 的插入位置（节点级副作用截取的起点）。
type CSSMark struct {
	desktop, tablet, mobile, hover, active int
	contAuto, contTheme, contLocal         int
	topLevel                               int
	custom                                 int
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
	CSSKindDesktop        = "desktop"
	CSSKindTablet         = "tablet"
	CSSKindMobile         = "mobile"
	CSSKindHover          = "hover"
	CSSKindActive         = "active"
	CSSKindContainerAuto  = "container-auto"
	CSSKindContainerTheme = "container-theme"
	CSSKindContainerLocal = "container-local"
	CSSKindTopLevel       = "top-level"
	CSSKindKeyframes      = "keyframes"
)

// Mark 返回当前插入位置。
func (b *CSSBuckets) Mark() CSSMark {
	if b == nil {
		return CSSMark{}
	}
	return CSSMark{
		desktop: len(b.desktop), tablet: len(b.tablet), mobile: len(b.mobile),
		hover: len(b.hover), active: len(b.active),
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
	appendRules(CSSKindDesktop, b.desktop, mark.desktop)
	appendRules(CSSKindTablet, b.tablet, mark.tablet)
	appendRules(CSSKindMobile, b.mobile, mark.mobile)
	appendRules(CSSKindHover, b.hover, mark.hover)
	appendRules(CSSKindActive, b.active, mark.active)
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
	case CSSKindHover:
		if b.seenAny("hover\x00"+rule.Rule, "hovernone"+rule.Rule) {
			return false
		}
		b.hover = append(b.hover, rule.Rule)
		return true
	case CSSKindActive:
		if b.seenRule(CSSKindActive, rule.Rule) {
			return false
		}
		b.active = append(b.active, rule.Rule)
		return true
	case CSSKindContainerAuto:
		if b.seenAny("container\x00" + rule.Rule) {
			return false
		}
		b.containersAuto = append(b.containersAuto, rule.Rule)
		return true
	case CSSKindContainerTheme:
		if b.seenAny("container\x00" + rule.Rule) {
			return false
		}
		b.containersTheme = append(b.containersTheme, rule.Rule)
		return true
	case CSSKindContainerLocal:
		if b.seenAny("container\x00" + rule.Rule) {
			return false
		}
		b.containersLocal = append(b.containersLocal, rule.Rule)
		return true
	case CSSKindTablet:
		if b.seenRule(BreakpointTablet, rule.Rule) {
			return false
		}
		b.tablet = append(b.tablet, rule.Rule)
		return true
	case CSSKindMobile:
		if b.seenRule(BreakpointMobile, rule.Rule) {
			return false
		}
		b.mobile = append(b.mobile, rule.Rule)
		return true
	default:
		if b.seenRule(BreakpointDesktop, rule.Rule) {
			return false
		}
		b.desktop = append(b.desktop, rule.Rule)
		return true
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

// seenAny 按渲染期实际使用的 key 格式判重，并在未命中时登记第一个 key。
//
// hover 与 hovernone 写的是两种不同 key（AddHover / AddHoverNone），
// container 的三类查询共用一个 key：回放时必须按同一套格式查，否则同一条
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
	if len(keys) > 0 {
		b.seen[keys[0]] = true
	}
	return false
}

// RenderRules 把一组 CSSRule 还原成 CSS 文本（画布节点级样式用）。
//
// 与 CSSBuckets.String/ContainerQueryCSS/TopLevelCSS 的分组口径保持一致：
// 断点规则各自包一层媒体查询、hover/active 平铺、容器规则回到 @layer、
// 关键帧按 Name 查目录（Rule 已是完整 @keyframes 文本）。
func RenderRules(rules []CSSRule) string {
	if len(rules) == 0 {
		return ""
	}
	var desktop, tablet, mobile, hover, active []string
	var keyframes []string
	containers := map[string][]string{}
	var topLevel []string
	for _, rule := range rules {
		switch rule.Kind {
		case CSSKindDesktop:
			desktop = append(desktop, rule.Rule)
		case CSSKindTablet:
			tablet = append(tablet, rule.Rule)
		case CSSKindMobile:
			mobile = append(mobile, rule.Rule)
		case CSSKindHover:
			hover = append(hover, rule.Rule)
		case CSSKindActive:
			active = append(active, rule.Rule)
		case CSSKindContainerAuto, CSSKindContainerTheme, CSSKindContainerLocal:
			containers[rule.Kind] = append(containers[rule.Kind], rule.Rule)
		case CSSKindTopLevel:
			topLevel = append(topLevel, rule.Rule)
		case CSSKindKeyframes:
			keyframes = append(keyframes, rule.Rule)
		default:
			desktop = append(desktop, rule.Rule)
		}
	}

	parts := make([]string, 0, len(desktop)+len(tablet)+len(mobile)+4)
	parts = append(parts, keyframes...)
	parts = append(parts, mergeScopeSiblings(desktop)...)
	if len(tablet) > 0 {
		parts = append(parts, fmt.Sprintf("%s {\n%s\n}", breakpointMedia[BreakpointTablet], strings.Join(mergeScopeSiblings(tablet), "\n")))
	}
	if len(mobile) > 0 {
		parts = append(parts, fmt.Sprintf("%s {\n%s\n}", breakpointMedia[BreakpointMobile], strings.Join(mergeScopeSiblings(mobile), "\n")))
	}
	parts = append(parts, mergeScopeSiblings(hover)...)
	parts = append(parts, mergeScopeSiblings(active)...)
	parts = append(parts, topLevel...)
	if layerCSS := renderContainerLayers(containers); layerCSS != "" {
		parts = append(parts, layerCSS)
	}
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
