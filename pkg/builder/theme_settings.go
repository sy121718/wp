package builder

import (
	"fmt"
	json "go_wp/pkg/jsonx"
	"html"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

type ThemeSettings struct {
	// SchemaVersion 是主题设置 JSON 顶层版本号（导出/导入时校验）。
	SchemaVersion int `json:"schemaVersion,omitempty"`

	Colors ThemeColors `json:"colors,omitempty"`

	Typography ThemeTypography `json:"typography,omitempty"`

	Button ThemeButton `json:"button,omitempty"`

	Surface ThemeSurface `json:"surface,omitempty"`

	Motion ThemeMotion `json:"motion,omitempty"`

	Images ThemeImages `json:"images,omitempty"`

	MobileToolbar ThemeMobileToolbar `json:"mobileToolbar,omitempty"`

	ThemeID string `json:"themeId,omitempty"`
}

// ThemeMobileToolbarItem 描述移动端底部栏的单个自定义入口。
type ThemeMobileToolbarItem struct {
	Label string `json:"label,omitempty"`
	URL   string `json:"url,omitempty"`
	Icon  string `json:"icon,omitempty"`
}

// ThemeMobileToolbar 配置移动端底部快捷导航栏。
type ThemeMobileToolbar struct {
	Enabled     string                   `json:"enabled,omitempty"`
	Items       string                   `json:"items,omitempty"`
	Custom      []ThemeMobileToolbarItem `json:"custom,omitempty"`
	ShowLabels  string                   `json:"showLabels,omitempty"`
	Scheme      string                   `json:"scheme,omitempty"`
	AutoHide    string                   `json:"autoHide,omitempty"`
	ThemeToggle string                   `json:"themeToggle,omitempty"`
}

type ThemeImages struct {
	LazyLoad string `json:"lazyLoad,omitempty"`

	Skeleton *bool `json:"skeleton,omitempty"`
}

func (t *ThemeSettings) LazyLoadEnabled() bool {
	if t == nil {
		return true
	}
	return t.Images.LazyLoad != "off"
}

func (t *ThemeSettings) SkeletonEnabled() bool {
	return t != nil && t.Images.Skeleton != nil && *t.Images.Skeleton
}

const reducedMotionCSS = `@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0.01ms !important;
  }
}`

func (t *ThemeSettings) ReducedMotionCSS() string {
	return reducedMotionCSS
}

const viewTransitionsCSS = `@view-transition {
  navigation: auto;
}`

var allowedViewTransitionStyles = map[string]bool{
	"":            true,
	"off":         true,
	"fade":        true,
	"wipe-left":   true,
	"clip-reveal": true,
	"scale-fade":  true,
}

func (t *ThemeSettings) ViewTransitionsCSS() string {
	if t == nil {
		return ""
	}
	style := strings.TrimSpace(t.Motion.ViewTransitionStyle)
	if style == "off" || (style == "" && (t.Motion.ViewTransitions == nil || !*t.Motion.ViewTransitions)) {
		return ""
	}
	switch style {
	case "wipe-left":
		return viewTransitionsCSS + `
::view-transition-old(root) {
  animation: sky-vt-wipe-old 0.52s var(--sky-ease-out, cubic-bezier(0.22, 1, 0.36, 1)) both;
}
::view-transition-new(root) {
  animation: sky-vt-wipe-new 0.52s var(--sky-ease-out, cubic-bezier(0.22, 1, 0.36, 1)) both;
}
@keyframes sky-vt-wipe-old {
  from { opacity: 1; transform: translateX(0); }
  to { opacity: 0.72; transform: translateX(-16%); }
}
@keyframes sky-vt-wipe-new {
  from { clip-path: inset(0 0 0 100%); transform: translateX(6%); }
  to { clip-path: inset(0 0 0 0); transform: translateX(0); }
}`
	case "clip-reveal":
		return viewTransitionsCSS + `
::view-transition-old(root) {
  animation: sky-vt-clip-old 0.48s var(--sky-ease-out, cubic-bezier(0.22, 1, 0.36, 1)) both;
}
::view-transition-new(root) {
  animation: sky-vt-clip-new 0.56s var(--sky-ease-out, cubic-bezier(0.22, 1, 0.36, 1)) both;
}
@keyframes sky-vt-clip-old {
  from { opacity: 1; }
  to { opacity: 0.65; transform: scale(0.98); }
}
@keyframes sky-vt-clip-new {
  from { clip-path: inset(100% 0 0 0); }
  to { clip-path: inset(0 0 0 0); }
}`
	case "scale-fade":
		return viewTransitionsCSS + `
::view-transition-old(root) {
  animation: sky-vt-scale-old 0.36s ease-out both;
}
::view-transition-new(root) {
  animation: sky-vt-scale-new 0.44s cubic-bezier(0.16, 1, 0.3, 1) both;
}
@keyframes sky-vt-scale-old {
  from { opacity: 1; transform: scale(1); }
  to { opacity: 0; transform: scale(0.96); }
}
@keyframes sky-vt-scale-new {
  from { opacity: 0; transform: scale(1.03); }
  to { opacity: 1; transform: scale(1); }
}`
	case "fade":
		return viewTransitionsCSS + `
::view-transition-old(root),
::view-transition-new(root) {
  animation-duration: 0.32s;
}`
	default:
		return viewTransitionsCSS
	}
}

func (t *ThemeSettings) motionDefaults() core.MotionDefaults {
	if t == nil {
		return core.MotionDefaults{}
	}
	return core.MotionDefaults{Profile: t.Motion.Profile, Hover: t.Motion.DefaultHover, Active: t.Motion.DefaultActive}
}
func (t *ThemeSettings) RevealInheritOf() string {
	if t != nil && t.Motion.Profile != "" {
		if t.Motion.Profile == "off" || t.Motion.DefaultEntrance == "off" {
			return "off"
		}
		return "on"
	}
	if t != nil && t.Motion.ScrollRevealDefault != nil && *t.Motion.ScrollRevealDefault {
		return "on"
	}
	return ""
}

func (t *ThemeSettings) RevealDefaultEntranceOf() string {
	if t != nil && (t.Motion.Profile == "off" || t.Motion.DefaultEntrance == "off") {
		return ""
	}
	if t != nil && t.Motion.Profile != "" {
		return t.Motion.DefaultEntrance
	}
	if t == nil || t.Motion.DefaultEntrance == "" {
		return "fade-in-up"
	}
	return t.Motion.DefaultEntrance
}

type ThemeColors struct {
	Primary    string `json:"primary,omitempty"`
	Secondary  string `json:"secondary,omitempty"`
	Accent     string `json:"accent,omitempty"`
	Success    string `json:"success,omitempty"`
	Warning    string `json:"warning,omitempty"`
	Danger     string `json:"danger,omitempty"`
	Text       string `json:"text,omitempty"`
	Heading    string `json:"heading,omitempty"`
	Background string `json:"background,omitempty"`
	Surface    string `json:"surface,omitempty"`
	Border     string `json:"border,omitempty"`

	// Dark 是可选的显式暗色色板；未填但开启 auto/toggle 时按亮色板自动派生初值。
	Dark *ThemeColors `json:"dark,omitempty"`

	ColorSchemeMode string `json:"colorSchemeMode,omitempty"`
}

type ThemeTypography struct {
	Heading ThemeHeadingStyle `json:"heading,omitempty"`

	Body ThemeBodyStyle `json:"body,omitempty"`

	Link ThemeLinkStyle `json:"link,omitempty"`

	// Scale 是可选排版比例尺（如 1.2 / 1.25），驱动 --sky-fs-* 流体字号。
	Scale string `json:"scale,omitempty"`

	// Accent 是可选装饰/手写字体族，驱动 --sky-accent-font 令牌。
	Accent string `json:"accent,omitempty"`

	// CustomFonts 登记自托管 .woff2 字体（family + url），编译期输出 @font-face。
	CustomFonts []ThemeCustomFont `json:"customFonts,omitempty"`
}

type ThemeCustomFont struct {
	Family string `json:"family,omitempty"`
	URL    string `json:"url,omitempty"`
	Weight string `json:"weight,omitempty"`
	Style  string `json:"style,omitempty"`
}

type ThemeHeadingStyle struct {
	Color      string `json:"color,omitempty"`
	FontWeight string `json:"fontWeight,omitempty"`
	FontSize   string `json:"fontSize,omitempty"`
	Spacing    string `json:"spacing,omitempty"`
	FontFamily string `json:"fontFamily,omitempty"`
}

type ThemeBodyStyle struct {
	Color      string `json:"color,omitempty"`
	FontSize   string `json:"fontSize,omitempty"`
	LineHeight string `json:"lineHeight,omitempty"`
	FontFamily string `json:"fontFamily,omitempty"`
}

type ThemeLinkStyle struct {
	Color      string `json:"color,omitempty"`
	HoverColor string `json:"hoverColor,omitempty"`
	Underline  string `json:"underline,omitempty"`
}

type ThemeButton struct {
	Background      string `json:"background,omitempty"`
	Color           string `json:"color,omitempty"`
	Radius          string `json:"radius,omitempty"`
	FontWeight      string `json:"fontWeight,omitempty"`
	PaddingY        string `json:"paddingY,omitempty"`
	PaddingX        string `json:"paddingX,omitempty"`
	HoverBackground string `json:"hoverBackground,omitempty"`
	HoverColor      string `json:"hoverColor,omitempty"`

	BorderWidth string `json:"borderWidth,omitempty"`
	BorderStyle string `json:"borderStyle,omitempty"`
	BorderColor string `json:"borderColor,omitempty"`
	Shadow      string `json:"shadow,omitempty"`
}

type ThemeSurface struct {
	Radius      string `json:"radius,omitempty"`
	BorderWidth string `json:"borderWidth,omitempty"`
	BorderColor string `json:"borderColor,omitempty"`
	Shadow      string `json:"shadow,omitempty"`
	Density     string `json:"density,omitempty"`
}

type ThemeMotion struct {
	Profile       string `json:"profile,omitempty"`
	DefaultHover  string `json:"defaultHover,omitempty"`
	DefaultActive string `json:"defaultActive,omitempty"`

	TransitionDuration string `json:"transitionDuration,omitempty"`

	Easing string `json:"easing,omitempty"`

	DefaultEntrance string `json:"defaultEntrance,omitempty"`

	ViewTransitions *bool `json:"viewTransitions,omitempty"`

	ViewTransitionStyle string `json:"viewTransitionStyle,omitempty"`

	ScrollRevealDefault *bool `json:"scrollRevealDefault,omitempty"`

	// ScrollProgress 控制全局顶部滚动进度条："" / "off" = 关闭，"top-bar" = 顶部彩虹进度条。
	ScrollProgress string `json:"scrollProgress,omitempty"`
}

var allowedScrollProgressModes = map[string]bool{
	"":        true,
	"off":     true,
	"top-bar": true,
}

func (t *ThemeSettings) ScrollProgressEnabled() bool {
	return t != nil && strings.TrimSpace(t.Motion.ScrollProgress) == "top-bar"
}

const scrollProgressCSS = `.sky-scroll-progress{position:fixed;top:0;left:0;right:0;height:3px;z-index:999;pointer-events:none;transform-origin:0 50%;transform:scaleX(0);background:linear-gradient(90deg,var(--sky-c-primary,#ff5c8a),var(--sky-c-accent,#14b5c7),var(--sky-c-secondary,#ffd05a))}
@supports (animation-timeline: scroll()){
  .sky-scroll-progress{animation:sky-scroll-progress-scale linear both;animation-timeline:scroll(root)}
  @keyframes sky-scroll-progress-scale{from{transform:scaleX(0)}to{transform:scaleX(1)}}
}`

func (t *ThemeSettings) ScrollProgressCSS() string {
	if !t.ScrollProgressEnabled() {
		return ""
	}
	return scrollProgressCSS
}

// surfaceShade 把文字色按 (100-surfacePct)% 混进表面色，得到次级表面。
// 只认 #rgb / #rrggbb；其他写法返回 false，由组件兜底色接手。
func surfaceShade(surface, text string, surfacePct int) (string, bool) {
	sr, sg, sb, ok := parseHexColor(surface)
	if !ok {
		return "", false
	}
	tr, tg, tb, ok := parseHexColor(text)
	if !ok {
		return "", false
	}
	mix := func(a, b int) int { return (a*surfacePct + b*(100-surfacePct)) / 100 }
	return fmt.Sprintf("#%02x%02x%02x", mix(sr, tr), mix(sg, tg), mix(sb, tb)), true
}

func parseHexColor(v string) (int, int, int, bool) {
	v = strings.TrimSpace(v)
	if len(v) < 2 || v[0] != '#' {
		return 0, 0, 0, false
	}
	h := v[1:]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return 0, 0, 0, false
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(n>>16) & 0xff, int(n>>8) & 0xff, int(n) & 0xff, true
}

func themeVars(t *ThemeSettings) []string {
	if t == nil {
		return nil
	}
	var out []string
	add := func(name, val string) {
		// 防御性兜底：任何绕过 ValidateThemeSettings 的脏数据都不得拼进 <style> 块。
		if val != "" && isSafeCSS(val) {
			out = append(out, fmt.Sprintf("--sky-%s: %s", name, val))
		}
	}

	switch t.Surface.Density {
	case "compact":
		out = append(out, "--sky-density-pad: 8px", "--sky-density-gap: 16px", "--sky-density: compact")
	case "cozy":
		out = append(out, "--sky-density-pad: 24px", "--sky-density-gap: 32px", "--sky-density: cozy")
	}

	c := t.Colors
	add("c-primary", c.Primary)
	add("c-secondary", c.Secondary)
	add("c-accent", c.Accent)
	add("c-success", c.Success)
	add("c-warning", c.Warning)
	add("c-danger", c.Danger)
	add("c-text", c.Text)
	add("c-heading", c.Heading)
	add("c-bg", c.Background)
	add("c-surface", c.Surface)
	// 次级表面（表头底、条纹、进度轨道）没有独立设置项：由表面色掺入少量文字色派生。
	// 只在两端都是 #hex 时产出，其他写法交给组件自带的兜底色，避免把浏览器不支持的
	// 表达式写进产物。
	if shade, ok := surfaceShade(c.Surface, c.Text, 96); ok {
		add("c-surface-muted", shade)
	}
	if shade, ok := surfaceShade(c.Surface, c.Text, 94); ok {
		add("c-surface-alt", shade)
	}
	if sec, ok := surfaceShade(c.Text, c.Surface, 75); ok {
		add("c-text-secondary", sec)
	}
	if deep, ok := surfaceShade(c.Primary, "#000000", 84); ok {
		add("c-primary-deep", deep)
	}
	if weak, ok := surfaceShade(c.Primary, c.Background, 14); ok {
		add("c-primary-weak", weak)
	}
	if target := onColorFor(c.Primary); target != "" {
		add("c-on-primary", target)
	}
	if muted, ok := surfaceShade(c.Text, c.Background, 68); ok {
		add("c-text-muted", muted)
	}
	if strong, ok := surfaceShade(c.Border, c.Text, 78); ok {
		add("c-border-strong", strong)
	}
	if soft, ok := surfaceShade(c.Background, c.Text, 96); ok {
		add("c-bg-soft", soft)
	}
	add("c-border", c.Border)
	for _, tok := range []struct{ name, val string }{
		{"space-1", "4px"}, {"space-2", "8px"}, {"space-3", "12px"}, {"space-4", "16px"},
		{"space-5", "20px"}, {"space-6", "24px"}, {"space-7", "32px"}, {"space-8", "40px"},
		{"space-9", "48px"}, {"space-10", "64px"},
		{"fs-xs", "12px"}, {"fs-sm", "14px"}, {"fs-md", "16px"}, {"fs-lg", "18px"},
		{"fs-xl", "20px"}, {"fs-2xl", "24px"}, {"fs-3xl", "30px"},
		{"radius-pill", "9999px"},
	} {
		add(tok.name, tok.val)
	}

	h := t.Typography.Heading
	add("heading-color", h.Color)
	add("heading-weight", h.FontWeight)
	add("heading-size", h.FontSize)
	add("heading-spacing", h.Spacing)
	add("heading-font", h.FontFamily)

	b := t.Typography.Body
	add("body-color", b.Color)
	add("body-size", b.FontSize)
	add("body-line", b.LineHeight)
	add("body-font", b.FontFamily)
	if v := strings.TrimSpace(t.Typography.Accent); v != "" && safeFontFamily(v) {
		out = append(out, fmt.Sprintf("--sky-accent-font: %s", v))
	}

	l := t.Typography.Link
	add("link-color", l.Color)
	add("link-hover", l.HoverColor)
	add("link-underline", l.Underline)

	btn := t.Button
	add("btn-bg", btn.Background)
	add("btn-color", btn.Color)
	add("btn-radius", btn.Radius)
	add("btn-weight", btn.FontWeight)
	add("btn-py", btn.PaddingY)
	add("btn-px", btn.PaddingX)
	add("btn-hover-bg", btn.HoverBackground)
	add("btn-hover-color", btn.HoverColor)
	add("btn-border-width", btn.BorderWidth)
	add("btn-border-style", btn.BorderStyle)
	add("btn-border-color", btn.BorderColor)
	add("btn-shadow", btn.Shadow)

	// 表面组：这三项必须落到组件真正引用的变量名上，否则后台改了前台不动。
	//
	// 组件样式里引用的是分档令牌 `--sky-radius-sm/md/lg/xl/pill`
	// （见 pkg/builder/components/**/*.css），而设置只给一个「全局圆角」，
	// 因此这里按比例派生五档：lg 就是设置的基准值，sm/md/xl 随它缩放。
	// 派生后组件里现成的 `var(--sky-radius-lg, 8px)` 才真正生效；
	// 设置留空时不输出，组件继续用各自的 fallback。
	s := t.Surface
	for _, tier := range radiusTiers(s.Radius) {
		add(tier.name, tier.value)
	}
	add("border-width", s.BorderWidth)
	// 边框色归 colors.border 独占：此前 surface.borderColor 也写 --sky-c-border，
	// 后写覆盖先写，两个后台字段改哪个都只生效一个。语义上「边框色」只有一处。
	//
	// 默认阴影：设置里存的是档位名（sm/md/lg/xl），必须换算成真实 box-shadow 值，
	// 否则 `--sky-shadow: md` 是非法 CSS，组件引用它等于没有阴影。
	add("shadow", shadowValueOf(s.Shadow))
	// 四个档位各自成变量：组件按档位引用 `var(--sky-shadow-<档>)`。
	// 站点选了哪一档只决定「默认」，其余档位仍要可用（组件可以各自配不同档）。
	for _, level := range []string{"sm", "md", "lg", "xl"} {
		add("shadow-"+level, shadowLevelValues[level])
	}
	// 全站五档层级尺度：漂浮挂件 / 吸顶区块 / 下拉菜单 / 侧滑抽屉 / 阻塞模态层。
	for _, z := range []struct{ name, val string }{
		{"z-float", "25"},
		{"z-sticky", "30"},
		{"z-dropdown", "50"},
		{"z-drawer", "60"},
		{"z-modal", "900"},
	} {
		add(z.name, z.val)
	}

	m := t.Motion
	add("tr-duration", transitionDurationValue(m.TransitionDuration))
	add("easing", m.Easing)
	add("ease-out", core.EaseExpoOut)
	add("ease-spring", core.EaseSpringOut)
	return out
}

// transitionDurationValue 把主题里的过渡时长规范成合法 CSS 时间值：
// 已带 ms/s 单位的值原样保留，纯数字补 ms，其余交给 isSafeCSS 判定。
func transitionDurationValue(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.HasSuffix(v, "ms") || strings.HasSuffix(v, "s") {
		return v
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil {
		return v + "ms"
	}
	return v
}

// themeVar 是一个「变量名 → 值」对，供分档派生使用。
type themeVar struct {
	name  string
	value string
}

// radiusScale 是「全局圆角」相对 lg 档的缩放比：lg 为 1，其余按视觉等差。
//
// 取值来自组件现有 fallback（sm 4px / md 6px / lg 8px / xl 12px），
// 即设置 8px 时派生结果与今天的实际观感完全一致 —— 打开设置不会让存量页面跳变。
var radiusScale = []struct {
	name  string
	ratio float64
}{
	{name: "radius-sm", ratio: 0.5},
	{name: "radius-md", ratio: 0.75},
	{name: "radius-lg", ratio: 1},
	{name: "radius-xl", ratio: 1.5},
}

// radiusTiers 把单个「全局圆角」派生为组件引用的五档令牌。
//
// 输入非法（不是 px 数值）时返回 nil：设置校验已先行拦截，这里只做防御，
// 不把非法值写进产物。pill 不派生 —— 它固定是胶囊形，与基准圆角无关。
func radiusTiers(base string) []themeVar {
	base = strings.TrimSpace(base)
	if base == "" {
		return nil
	}
	px, ok := parsePx(base)
	if !ok {
		return nil
	}
	out := make([]themeVar, 0, len(radiusScale))
	for _, tier := range radiusScale {
		v := px * tier.ratio
		out = append(out, themeVar{name: tier.name, value: formatPx(v)})
	}
	return out
}

// shadowLevelValues 是阴影档位 → 真实 box-shadow 值，必须与 container 的
// shadowLevels 逐字一致：同一个「大」档在容器和别处必须是同一种阴影。
var shadowLevelValues = map[string]string{
	"sm": "0 1px 3px rgba(0,0,0,0.12)",
	"md": "0 4px 12px rgba(0,0,0,0.12)",
	"lg": "0 10px 28px rgba(0,0,0,0.16)",
	"xl": "0 20px 48px rgba(0,0,0,0.2)",
}

// shadowValueOf 把档位名换算成可用的 box-shadow 值。
//
// 设置存的是 "md" 这类档位名；直接写进 `--sky-shadow: md` 是非法 CSS。
// "none"/"无" 表示显式去掉阴影；其余未知值一律不输出，交给组件 fallback。
func shadowValueOf(level string) string {
	switch strings.TrimSpace(level) {
	case "none", "无":
		return "none"
	}
	return shadowLevelValues[strings.TrimSpace(level)]
}

// parsePx 解析 "10px" 这类简单长度值；只接受非负整数或一位小数。
func parsePx(v string) (float64, bool) {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "px"))
	if v == "" {
		return 0, false
	}
	var n float64
	if _, err := fmt.Sscanf(v, "%g", &n); err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// formatPx 输出整数 px，避免 5.50px 这类无意义的小数位。
func formatPx(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%dpx", int64(v))
	}
	return fmt.Sprintf("%.1fpx", v)
}

func ThemeVarsCSS(t *ThemeSettings) string {
	vars := themeVars(t)

	if id := themeIDSafe(t.GetThemeID()); id != "" {
		vars = append(vars, "--sky-theme-id: "+id)
	}
	if len(vars) == 0 {
		return ""
	}
	out := ":root{\n  " + strings.Join(vars, ";\n  ") + ";\n}"

	mode := strings.ToLower(strings.TrimSpace(t.Colors.ColorSchemeMode))
	if mode == "" {
		mode = "light"
	}
	if mode == "auto" || mode == "toggle" || mode == "dark" {
		dv := darkVarsCSS(t.Colors, t.Colors.Dark)
		if len(dv) > 0 {
			body := ":root{\n  " + strings.Join(dv, ";\n  ") + ";\n}"
			if mode == "auto" {
				out += "\n@media (prefers-color-scheme: dark){\n" + body + "\n}"
			}
			if mode == "toggle" || mode == "auto" {
				out += "\n:root[data-theme=\"dark\"]{\n  " + strings.Join(dv, ";\n  ") + ";\n}"
			} else if mode == "dark" {
				out += "\n" + body
			}
		}
	}
	if fonts := customFontsCSS(t.Typography.CustomFonts); fonts != "" {
		out += "\n" + fonts
	}
	if scale := strings.TrimSpace(t.Typography.Scale); scale != "" {
		if v, err := strconv.ParseFloat(scale, 64); err == nil && v >= 1.05 && v <= 1.6 {
			base := 16.0
			for i, name := range []string{"fs-md", "fs-lg", "fs-xl", "fs-2xl", "fs-3xl"} {
				size := base * powFloat(v, float64(i))
				out += fmt.Sprintf("\n:root{--sky-%s: clamp(%.2fpx, %.2fvw + %.2fpx, %.2fpx)}", name, size*0.85, 1.2, size*0.5, size*1.35)
			}
		}
	}

	var elemRules []string
	if strings.TrimSpace(t.Typography.Heading.FontFamily) != "" {
		elemRules = append(elemRules, "h1,h2,h3,h4,h5,h6{font-family:var(--sky-heading-font,inherit)}")
	}
	if strings.TrimSpace(t.Typography.Body.FontFamily) != "" {
		elemRules = append(elemRules, "body{font-family:var(--sky-body-font,inherit)}")
	}

	// 正文字号与行高此前只产出变量、无人消费，后台改主题不会生效。
	var bodyType []string
	if strings.TrimSpace(t.Typography.Body.FontSize) != "" {
		bodyType = append(bodyType, "font-size:var(--sky-body-size,inherit)")
	}
	if strings.TrimSpace(t.Typography.Body.LineHeight) != "" {
		bodyType = append(bodyType, "line-height:var(--sky-body-line,inherit)")
	}
	if len(bodyType) > 0 {
		elemRules = append(elemRules, "body{"+strings.Join(bodyType, ";")+"}")
	}

	if strings.TrimSpace(t.Typography.Body.Color) != "" {
		elemRules = append(elemRules, "body{color:var(--sky-body-color,inherit)}")
	}

	if strings.TrimSpace(t.Colors.Background) != "" {
		elemRules = append(elemRules, "body{background-color:var(--sky-c-bg,transparent)}")
	}
	if len(elemRules) > 0 {
		// 在任何 @layer 块打开前锁定整站层序，保证主题基准元素规则落在最低层 @layer sky-reset，
		// 不压过页面级背景覆写（后声明的 compileSettingsCSS）或高层组件/节点样式。
		out += "\n" + core.LayerOrderDecl + "\n@layer sky-reset {\n" + strings.Join(elemRules, "\n") + "\n}"
	}
	return out
}

func (t *ThemeSettings) GetThemeID() string {
	if t == nil {
		return ""
	}
	return t.ThemeID
}

func themeIDSafe(id string) string {
	if id == "" {
		return ""
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return ""
		}
	}
	return `"` + id + `"`
}

func ValidateThemeSettings(t *ThemeSettings) (err error) {
	if t == nil {
		return nil
	}
	check := func(name, val string) error {
		if val != "" && !isSafeCSS(val) {
			return fmt.Errorf("主题设置 %s 值非法: %q", name, val)
		}
		return nil
	}
	c := t.Colors
	for k, v := range map[string]string{
		"主色": c.Primary, "次色": c.Secondary, "点缀色": c.Accent,
		"成功色": c.Success, "警告色": c.Warning, "危险色": c.Danger,
		"正文色": c.Text, "标题色": c.Heading, "背景色": c.Background,
		"面板色": c.Surface, "边框色": c.Border,
	} {
		if err := check(k, v); err != nil {
			return err
		}
	}
	h := t.Typography.Heading
	for k, v := range map[string]string{
		"标题颜色": h.Color, "标题字重": h.FontWeight, "标题字号": h.FontSize,
		"标题间距": h.Spacing,
	} {
		if err := check(k, v); err != nil {
			return err
		}
	}
	if h.FontFamily != "" && !safeFontFamily(h.FontFamily) {
		return fmt.Errorf("主题设置 标题字体 值非法: %q", h.FontFamily)
	}
	b := t.Typography.Body
	for k, v := range map[string]string{
		"正文颜色": b.Color, "正文字号": b.FontSize, "正文行高": b.LineHeight,
	} {
		if err := check(k, v); err != nil {
			return err
		}
	}
	if b.FontFamily != "" && !safeFontFamily(b.FontFamily) {
		return fmt.Errorf("主题设置 正文字体 值非法: %q", b.FontFamily)
	}
	if t.Typography.Accent != "" && !safeFontFamily(t.Typography.Accent) {
		return fmt.Errorf("主题设置 装饰字体 值非法: %q", t.Typography.Accent)
	}
	if mode := strings.ToLower(strings.TrimSpace(t.Colors.ColorSchemeMode)); mode != "" &&
		mode != "light" && mode != "dark" && mode != "auto" && mode != "toggle" {
		return fmt.Errorf("主题设置 色彩模式 值非法: %q", t.Colors.ColorSchemeMode)
	}
	if t.Colors.Dark != nil {
		for k, v := range map[string]string{
			"暗色主色": t.Colors.Dark.Primary, "暗色正文色": t.Colors.Dark.Text,
			"暗色标题色": t.Colors.Dark.Heading, "暗色背景色": t.Colors.Dark.Background,
			"暗色面板色": t.Colors.Dark.Surface, "暗色边框色": t.Colors.Dark.Border,
		} {
			if err := check(k, v); err != nil {
				return err
			}
		}
	}
	for _, f := range t.Typography.CustomFonts {
		if strings.TrimSpace(f.Family) == "" || !safeFontFamily(f.Family) || !core.IsSafeURL(f.URL) {
			return fmt.Errorf("主题设置 自定义字体 值非法: %+v", f)
		}
		if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(f.URL)), ".woff2") {
			return fmt.Errorf("主题设置 自定义字体只支持自托管 .woff2: %q", f.URL)
		}
	}
	if scale := strings.TrimSpace(t.Typography.Scale); scale != "" {
		if v, err := strconv.ParseFloat(scale, 64); err != nil || v < 1.05 || v > 1.6 {
			return fmt.Errorf("主题设置 排版比例尺 值非法: %q", scale)
		}
	}
	l := t.Typography.Link
	for k, v := range map[string]string{
		"链接颜色": l.Color, "链接悬停色": l.HoverColor, "链接下划线": l.Underline,
	} {
		if err := check(k, v); err != nil {
			return err
		}
	}
	btn := t.Button
	for k, v := range map[string]string{
		"按钮背景": btn.Background, "按钮文字色": btn.Color, "按钮圆角": btn.Radius,
		"按钮字重": btn.FontWeight, "按钮纵向内边距": btn.PaddingY, "按钮横向内边距": btn.PaddingX,
		"按钮悬停背景": btn.HoverBackground, "按钮悬停文字色": btn.HoverColor,
		"按钮边框宽": btn.BorderWidth, "按钮边框样式": btn.BorderStyle,
		"按钮边框色": btn.BorderColor, "按钮阴影": btn.Shadow,
	} {
		if err := check(k, v); err != nil {
			return err
		}
	}
	s := t.Surface
	for k, v := range map[string]string{
		"全局圆角": s.Radius, "全局边框宽": s.BorderWidth, "全局边框色": s.BorderColor, "默认阴影": s.Shadow,
	} {
		if err := check(k, v); err != nil {
			return err
		}
	}
	m := t.Motion
	if err := t.motionDefaults().Validate(); err != nil {
		return err
	}
	if m.DefaultEntrance != "off" && !core.EffectAllowed(core.KindEntrance, m.DefaultEntrance) {
		return fmt.Errorf("无效的默认入场 %q", m.DefaultEntrance)
	}
	if !allowedViewTransitionStyles[strings.TrimSpace(m.ViewTransitionStyle)] {
		return fmt.Errorf("无效的跨页转场预设: %q", m.ViewTransitionStyle)
	}
	if !allowedScrollProgressModes[strings.TrimSpace(m.ScrollProgress)] {
		return fmt.Errorf("无效的滚动进度条预设: %q", m.ScrollProgress)
	}
	for k, v := range map[string]string{
		"过渡时长": m.TransitionDuration, "缓动": m.Easing, "默认入场": m.DefaultEntrance,
	} {
		if err := check(k, v); err != nil {
			return err
		}
	}
	if err := validateMobileToolbar(t.MobileToolbar); err != nil {
		return err
	}
	return nil
}

func ParseThemeSettings(data json.RawMessage) (t *ThemeSettings, err error) {
	if len(data) == 0 {
		return &ThemeSettings{}, nil
	}
	t = &ThemeSettings{}
	if err = json.Unmarshal(data, t); err != nil {
		return nil, fmt.Errorf("主题设置解析失败: %w", err)
	}
	if err = ValidateThemeSettings(t); err != nil {
		return nil, err
	}
	return t, nil
}

func isSafeCSS(v string) bool {
	return core.IsSafeCSSValue(v)
}

// safeFontFamily 放行含引号的多字体族声明，同时仍拒绝分号/花括号/协议等注入字符。
func safeFontFamily(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 300 {
		return false
	}
	lower := strings.ToLower(v)
	if strings.Contains(lower, "url(") || strings.ContainsAny(v, ";{}<>\\\n\r") {
		return false
	}
	for _, r := range v {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == ' ' || r == ',' || r == '-' || r == '_' || r == '"' || r == '\'' || r == '.'
		if !ok {
			return false
		}
	}
	return true
}

// deriveDarkPalette 在未显式提供暗色板时，按明度反转生成一组可用暗色初值。
func deriveDarkPalette(c ThemeColors) ThemeColors {
	d := ThemeColors{
		Primary: c.Primary, Secondary: c.Secondary, Accent: c.Accent,
		Success: c.Success, Warning: c.Warning, Danger: c.Danger,
		Text: "#e5e7eb", Heading: "#f8fafc", Background: "#0b1120",
		Surface: "#111827", Border: "#334155",
	}
	if r, g, b, ok := parseHexColor(c.Primary); ok && r+g+b > 600 {
		d.Primary = fmt.Sprintf("#%02x%02x%02x", int(float64(r)*0.72), int(float64(g)*0.72), int(float64(b)*0.8))
	}
	return d
}

func darkVarsCSS(base ThemeColors, dark *ThemeColors) []string {
	d := base
	if dark != nil {
		d = *dark
	} else {
		d = deriveDarkPalette(base)
	}
	var out []string
	add := func(name, val string) {
		if val != "" && isSafeCSS(val) {
			out = append(out, fmt.Sprintf("--sky-%s: %s", name, val))
		}
	}
	add("c-bg", d.Background)
	add("c-surface", d.Surface)
	add("c-text", d.Text)
	add("c-heading", d.Heading)
	add("c-border", d.Border)
	add("c-primary", d.Primary)
	if on := onColorFor(d.Primary); on != "" {
		add("c-on-primary", on)
	}
	return out
}

// customFontsCSS 输出去重后的 @font-face（强制 font-display: swap）。
func customFontsCSS(fonts []ThemeCustomFont) string {
	seen := map[string]bool{}
	var blocks []string
	for _, f := range fonts {
		family, url := strings.TrimSpace(f.Family), strings.TrimSpace(f.URL)
		if family == "" || url == "" || !safeFontFamily(family) || !core.IsSafeURL(url) {
			continue
		}
		key := family + "|" + url
		if seen[key] {
			continue
		}
		seen[key] = true
		weight := strings.TrimSpace(f.Weight)
		if weight == "" {
			weight = "400"
		}
		style := strings.TrimSpace(f.Style)
		if style == "" {
			style = "normal"
		}
		if !core.IsSafeCSSValue(weight) || !core.IsSafeCSSValue(style) {
			continue
		}
		blocks = append(blocks, fmt.Sprintf("@font-face{font-family:%q;src:url(%q) format(\"woff2\");font-weight:%s;font-style:%s;font-display:swap}", family, url, weight, style))
	}
	return strings.Join(blocks, "\n")
}

func powFloat(base, exp float64) float64 {
	result := 1.0
	for i := 0; i < int(exp); i++ {
		result *= base
	}
	return result
}

// ThemeFontPreloadLinks 为首屏实际使用的自托管字体输出 preload 链接（强制 woff2 + crossorigin）。
func ThemeFontPreloadLinks(t *ThemeSettings) string {
	if t == nil || len(t.Typography.CustomFonts) == 0 {
		return ""
	}
	refs := t.Typography.Body.FontFamily + " " + t.Typography.Heading.FontFamily + " " + t.Typography.Accent
	seen := map[string]bool{}
	var links []string
	for _, f := range t.Typography.CustomFonts {
		family, url := strings.TrimSpace(f.Family), strings.TrimSpace(f.URL)
		if family == "" || url == "" || !safeFontFamily(family) || !core.IsSafeURL(url) {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(url), ".woff2") {
			continue
		}
		if refs != " " && !strings.Contains(strings.ToLower(refs), strings.ToLower(family)) {
			continue
		}
		key := family + "|" + url
		if seen[key] {
			continue
		}
		seen[key] = true
		links = append(links, fmt.Sprintf(`<link rel="preload" as="font" type="font/woff2" crossorigin href="%s">`, html.EscapeString(url)))
	}
	return strings.Join(links, "\n")
}

// ThemePrefScriptEnabled 表示首屏是否需要读取用户亮暗偏好（auto/toggle/dark）。
func ThemePrefScriptEnabled(t *ThemeSettings) bool {
	if t == nil {
		return false
	}
	mode := strings.ToLower(strings.TrimSpace(t.Colors.ColorSchemeMode))
	return mode == "auto" || mode == "toggle" || mode == "dark"
}
