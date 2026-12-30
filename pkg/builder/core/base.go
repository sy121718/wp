package core

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	SafeValueRe = regexp.MustCompile(`^[A-Za-z0-9#%.,()\-+/:?=&_~ ]*$`)

	cssExternalURLRe = regexp.MustCompile(`(?i)url\s*\(\s*['"]?\s*(?:https?:|//)`)

	cssScriptProtocolRe = regexp.MustCompile(`(?i)\b(?:javascript|vbscript|livescript|mocha|data|blob|file|filesystem)\s*:`)

	cssLegacyExecRe = regexp.MustCompile(`(?i)(?:expression\s*\(|-moz-binding|\bbehavior\s*:)`)

	LengthValueRe = regexp.MustCompile(`^-?[A-Za-z0-9.%]+$`)
)

var ShadowPresets = map[string]string{
	"sm": "0 1px 3px rgba(0,0,0,0.12)",
	"md": "0 4px 12px rgba(0,0,0,0.12)",
	"lg": "0 10px 28px rgba(0,0,0,0.16)",
	"xl": "0 20px 48px rgba(0,0,0,0.2)",

	"neon": "0 0 8px rgba(59,130,246,.6), 0 0 24px rgba(59,130,246,.35)",
	"hard": "5px 6px 0 var(--sky-c-text, #1a1333)",
}

const negMarginLimit = 300

const zIndexLimit = 100

const hueRotateLimit = 360

func IsSafeCSSValue(v string) bool {
	if len(v) > 500 {
		return false
	}
	if !SafeValueRe.MatchString(v) {
		return false
	}
	if cssExternalURLRe.MatchString(v) {
		return false
	}

	probe := stripCSSValueNoise(v)
	if cssScriptProtocolRe.MatchString(probe) {
		return false
	}
	return !cssLegacyExecRe.MatchString(probe)
}

func stripCSSValueNoise(v string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r <= 0x20, r == 0x7f, r == 0x180e:
			return -1
		case r > 0x7f && unicode.IsSpace(r):
			return -1
		}
		return r
	}, v)
}

type Spacing struct {
	Top    string `json:"top,omitempty" l10n:"-"`
	Right  string `json:"right,omitempty" l10n:"-"`
	Bottom string `json:"bottom,omitempty" l10n:"-"`
	Left   string `json:"left,omitempty" l10n:"-"`
}

func (s Spacing) IsEmpty() bool {
	return s.Top == "" && s.Right == "" && s.Bottom == "" && s.Left == ""
}

func (s Spacing) CSS() string {
	if s.IsEmpty() {
		return ""
	}
	return strings.Join([]string{s.Top, s.Right, s.Bottom, s.Left}, " ")
}

type ResponsiveSpacing struct {
	Desktop Spacing `json:"desktop,omitempty"`
	Tablet  Spacing `json:"tablet,omitempty"`
	Mobile  Spacing `json:"mobile,omitempty"`
}

func validateSpacing(name string, s Spacing, allowNegative bool) (err error) {
	for side, v := range map[string]string{"上": s.Top, "右": s.Right, "下": s.Bottom, "左": s.Left} {
		if v == "" {
			continue
		}
		if !LengthValueRe.MatchString(v) || len(v) > 20 {
			return fmt.Errorf("无效的%s%s: %q", name, side, v)
		}
		if !allowNegative && strings.HasPrefix(v, "-") {
			return fmt.Errorf("%s%s不允许负值: %q", name, side, v)
		}
		if strings.HasPrefix(v, "-") {

			num := strings.TrimPrefix(v, "-")
			i := 0
			for i < len(num) && ((num[i] >= '0' && num[i] <= '9') || num[i] == '.') {
				i++
			}
			if i > 0 {
				if f, e := strconv.ParseFloat(num[:i], 64); e == nil && f > negMarginLimit {
					return fmt.Errorf("%s%s负值超出下限 -%dpx: %q", name, side, negMarginLimit, v)
				}
			}
		}
	}
	return nil
}

var cssDeclsUnsafeRe = regexp.MustCompile("[{}<>\"'\x60]")

func IsSafeCSSDecls(v string) bool {
	if len(v) > 500 {
		return false
	}
	if cssDeclsUnsafeRe.MatchString(v) {
		return false
	}
	low := strings.ToLower(v)
	for _, bad := range []string{"expression", "javascript:", "url(", "@import", "</"} {
		if strings.Contains(low, bad) {
			return false
		}
	}
	return true
}

func parseResponsiveDecls(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, ":") {
			continue
		}
		if !IsSafeCSSValue(part) {
			continue
		}
		out = append(out, part)
	}
	return out
}

var alignSelfMap = map[string]string{
	"start": "flex-start", "center": "center", "end": "flex-end",
	"stretch": "stretch", "baseline": "baseline", "auto": "auto",
}

// 定位与偏移的允许值：与 ct tag 里的 select 选项一一对应。
var (
	allowedPosition    = map[string]bool{"static": true, "relative": true, "absolute": true, "fixed": true, "sticky": true}
	allowedOffsetXDir  = map[string]bool{"left": true, "right": true, "both": true}
	allowedOffsetYDir  = map[string]bool{"top": true, "bottom": true, "both": true}
	allowedColSpan     = map[string]bool{"2": true, "3": true, "4": true, "5": true, "6": true, "7": true, "8": true, "9": true, "10": true, "12": true, "full": true}
	allowedRowSpan     = map[string]bool{"2": true, "3": true, "4": true}
	allowedChildOrder  = map[string]bool{"-1": true, "0": true, "1": true, "2": true, "3": true, "99": true}
	allowedFlexGrow    = map[string]bool{"0": true, "1": true, "2": true}
	allowedFontWeight  = map[string]bool{"100": true, "200": true, "300": true, "400": true, "500": true, "600": true, "700": true, "800": true, "900": true}
	allowedBorderSide  = map[string]bool{"": true, "all": true, "top": true, "right": true, "bottom": true, "left": true, "x": true, "y": true}
	rotateAngleRe      = regexp.MustCompile(`^(-?[0-9]+(?:\.[0-9]+)?)(deg|rad|grad|turn)$`)
	fontFamilyStackMap = map[string]string{
		"heading": "var(--sky-heading-font, ui-sans-serif, system-ui, -apple-system, sans-serif)",
		"body":    "var(--sky-body-font, ui-sans-serif, system-ui, -apple-system, sans-serif)",
		"accent":  "var(--sky-accent-font, var(--sky-heading-font, cursive, serif))",
		"sans":    "ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, sans-serif",
		"serif":   "Georgia, Cambria, Times New Roman, Times, serif",
		"mono":    "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace",
	}
)

type AdvancedProps struct {
	Margin ResponsiveSpacing `json:"margin,omitempty" ct:"spacing,sec=layout,label=外距"`

	Padding ResponsiveSpacing `json:"padding,omitempty" ct:"spacing,sec=layout,label=内距"`

	Width       ResponsiveString `json:"width,omitempty" ct:"rsize,sec=layout,label=宽度"`
	Height      ResponsiveString `json:"height,omitempty" ct:"rsize,sec=layout,label=高度"`
	MinWidth    ResponsiveString `json:"minWidth,omitempty" ct:"rsize,sec=layout,label=最小宽度"`
	MinHeight   ResponsiveString `json:"minHeight,omitempty" ct:"rsize,sec=layout,label=最小高度"`
	MaxWidth    ResponsiveString `json:"maxWidth,omitempty" ct:"rsize,sec=layout,label=最大宽度"`
	MaxHeight   ResponsiveString `json:"maxHeight,omitempty" ct:"rsize,sec=layout,label=最大高度"`
	AspectRatio ResponsiveString `json:"aspectRatio,omitempty" ct:"rtext,sec=layout,label=宽高比"`

	// 常用视觉一等字段：字号 / 文字色 / 背景色 / 覆盖层、高度与最小高度走三端响应。
	// 它们落在「基础样式」分组，检查器常规可见区就能改；customCss 仍是任意声明的兜底。
	// 留空不产出任何声明，存量文档与 golden 产物保持不变。
	FontSize        ResponsiveString `json:"fontSize,omitempty" ct:"rsize,min=0,max=300,sec=style,label=字号"`
	LineHeight      ResponsiveString `json:"lineHeight,omitempty" ct:"rtext,maxlen=40,sec=style,label=行高,placeholder=1.5"`
	FontFamily      string           `json:"fontFamily,omitempty" ct:"select,=跟随页面,heading=主题标题体,body=主题正文字体,accent=主题装饰体,sans=现代无衬线,serif=经典衬线体,mono=等宽代码体,sec=style,label=字体族" l10n:"-"`
	FontWeight      ResponsiveString `json:"fontWeight,omitempty" ct:"rselect,=沿用字体样式,100=极细100,200=纤细200,300=细体300,400=常规400,500=中等500,600=半粗600,700=粗体700,800=特粗800,900=重黑900,sec=style,label=字重"`
	LetterSpacing   string           `json:"letterSpacing,omitempty" ct:"dimension,maxlen=20,sec=style,label=字间距" l10n:"-"`
	Color           ResponsiveString `json:"color,omitempty" ct:"rtext,sec=style,label=文字颜色"`
	BackgroundColor ResponsiveString `json:"backgroundColor,omitempty" ct:"rtext,sec=background,label=背景颜色"`
	Overlay         ResponsiveString `json:"overlay,omitempty" ct:"rtext,sec=background,label=覆盖层颜色"`

	AlignSelf string           `json:"alignSelf,omitempty" ct:"select,auto=随父容器,start=起始,center=居中,end=末端,stretch=拉伸,baseline=基线,default=auto,sec=layout,label=自对齐" l10n:"-"`
	ColSpan   ResponsiveString `json:"colSpan,omitempty" ct:"rselect,=占 1 列,2=跨2列,3=跨3列,4=跨4列,5=跨5列,6=跨6列,7=跨7列,8=跨8列,9=跨9列,10=跨10列,12=跨12列,full=占满整行,sec=layout,label=网格跨列"`
	RowSpan   ResponsiveString `json:"rowSpan,omitempty" ct:"rselect,=占 1 行,2=跨2行,3=跨3行,4=跨4行,sec=layout,label=网格跨行"`
	Order     ResponsiveString `json:"order,omitempty" ct:"rselect,=原顺序,-1=置前(-1),0=标准(0),1=次序1,2=次序2,3=次序3,99=置后(99),sec=layout,label=排列次序"`
	FlexGrow  string           `json:"flexGrow,omitempty" ct:"select,=不扩展,0=固定不放大(0),1=自适应撑满(1),2=双倍占比(2),sec=layout,label=弹性占比" l10n:"-"`

	// 定位与偏移：与 Elementor 的 Position + 水平/垂直方向与偏移同一套语义，所有组件共用。
	// Position 为空时编译端一条声明都不输出，存量文档与 golden 产物因此保持不变。
	Position ResponsiveString `json:"position,omitempty" ct:"rselect,=继承,static=正常流,relative=相对定位,absolute=绝对定位,fixed=固定定位,sticky=粘性定位,sec=layout,label=定位"`

	// 偏移只在作者选了定位时生效（静态定位下 left/top 没有意义），所以检查器用 showif
	// 收起这四项：只有「定位」不是默认值时才显示。
	OffsetXDir ResponsiveString `json:"offsetXDir,omitempty" ct:"rselect,left=左,right=右,both=左右铺满,sec=layout,label=水平方向,showif=position:relative|absolute|fixed|sticky"`

	OffsetX ResponsiveString `json:"offsetX,omitempty" ct:"rsize,maxlen=20,sec=layout,label=水平偏移,showif=position:relative|absolute|fixed|sticky"`

	OffsetYDir ResponsiveString `json:"offsetYDir,omitempty" ct:"rselect,top=上,bottom=下,both=上下铺满,sec=layout,label=垂直方向,showif=position:relative|absolute|fixed|sticky"`

	OffsetY ResponsiveString `json:"offsetY,omitempty" ct:"rsize,maxlen=20,sec=layout,label=垂直偏移,showif=position:relative|absolute|fixed|sticky"`

	Border BorderProps `json:"border,omitempty" ct:"group"`

	Radius ResponsiveRadius `json:"radius,omitempty" ct:"group"`

	Shadow       string `json:"shadow,omitempty" ct:"select,sm=小,md=中,lg=大,xl=特大,neon=霓虹,hard=硬边,custom=自定义,sec=border,label=阴影" l10n:"-"`
	ShadowX      string `json:"shadowX,omitempty" ct:"dimension,maxlen=20,sec=border,label=水平偏移,showif=shadow:custom" l10n:"-"`
	ShadowY      string `json:"shadowY,omitempty" ct:"dimension,maxlen=20,sec=border,label=垂直偏移,showif=shadow:custom" l10n:"-"`
	ShadowBlur   string `json:"shadowBlur,omitempty" ct:"dimension,maxlen=20,sec=border,label=阴影模糊,showif=shadow:custom" l10n:"-"`
	ShadowSpread string `json:"shadowSpread,omitempty" ct:"dimension,maxlen=20,sec=border,label=阴影扩散,showif=shadow:custom" l10n:"-"`
	ShadowColor  string `json:"shadowColor,omitempty" ct:"color,maxlen=200,sec=border,label=阴影颜色,showif=shadow:custom" l10n:"-"`

	Surface string `json:"surface,omitempty" ct:"select,=标准,glass=玻璃拟态,liquid=液态玻璃,neumorph=新拟态,grain=微粒纹理,brutal=硬边拼贴,sec=border,label=表面质感" l10n:"-"`

	TextGradient string `json:"textGradient,omitempty" ct:"safe,maxlen=300,sec=style,label=渐变文字" l10n:"-"`

	Opacity int `json:"opacity,omitempty" ct:"int,min=0,max=100,sec=layout,label=不透明度(%)"`

	Rotate string `json:"rotate,omitempty" ct:"dimension,maxlen=20,sec=layout,label=旋转角度,placeholder=如 -1.5deg" l10n:"-"`

	HueRotate int `json:"hueRotate,omitempty" ct:"int,min=-360,max=360,sec=style,label=色相偏移(deg)"`

	HideOn HideOn `json:"hideOn,omitempty" ct:"group"`

	ZIndex int `json:"zIndex,omitempty" ct:"int,min=-100,max=100,sec=layout,label=Z-index"`

	Interaction InteractionProps `json:"interaction,omitempty"`

	// Workflow 节点级条件工作流：触发 → 条件（与/或/非）→ 动作。
	// 存白名单结构，不存表达式字符串；空规则不产出任何产物标记。
	Workflow *Workflow `json:"workflow,omitempty" ct:"workflow,sec=logic,label=逻辑"`

	// SyncGroup / SyncRole 多组件索引联动组：同页内填写相同组名的叠卡/页签/轮播/画廊将同步切换。
	SyncGroup string `json:"syncGroup,omitempty" ct:"text,maxlen=40,placeholder=如 showcase-1,help=同页内填写相同组名的叠卡/页签/轮播/画廊将同步切换,sec=logic,label=联动组" l10n:"-"`
	SyncRole  string `json:"syncRole,omitempty" ct:"select,=双向同步,source=仅主控,target=仅跟随,sec=logic,label=联动角色" l10n:"-"`

	TabletCSS string `json:"tabletCss,omitempty" ct:"cssdecls,maxlen=500,sec=responsive,label=平板端样式覆盖" l10n:"-"`

	MobileCSS string `json:"mobileCss,omitempty" ct:"cssdecls,maxlen=500,sec=responsive,label=手机端样式覆盖" l10n:"-"`

	// CustomCSS 作者自定义样式：只写声明（如 padding:20px; color:red），
	// 作用域由编译端限定到当前节点，作者不需要也不应该写选择器。
	CustomCSS string `json:"customCss,omitempty" ct:"cssdecls,maxlen=2000,sec=custom,label=自定义 CSS" l10n:"-"`
}

type BorderProps struct {
	Side  string `json:"side,omitempty" ct:"select,=四边全包,bottom=仅下边,top=仅上边,left=仅左边,right=仅右边,y=上下两边,x=左右两边,sec=border,label=边框生效边" l10n:"-"`
	Width string `json:"width,omitempty" ct:"dimension,maxlen=20,sec=border,label=边框宽度" l10n:"-"`
	Style string `json:"style,omitempty" ct:"select,solid=实线,dashed=虚线,dotted=点线,double=双线,sec=border,label=边框样式" l10n:"-"`
	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=border,label=边框颜色" l10n:"-"`

	Gradient string `json:"gradient,omitempty" ct:"safe,maxlen=300,sec=border,label=渐变边框,placeholder=linear-gradient(90deg,#f43f5e,#3b82f6),help=流动动画仅支持 conic-gradient 渐变" l10n:"-"`

	Flow bool `json:"flow,omitempty" ct:"bool,sec=border,label=边框流动"`
}

func (b BorderProps) IsSet() bool {
	return b.Width != "" || b.Style != "" || b.Color != "" || (b.Side != "" && b.Side != "all")
}

type RadiusProps struct {
	TopLeft     string `json:"topLeft,omitempty" ct:"dimension,maxlen=20,sec=radius,label=左上圆角" l10n:"-"`
	TopRight    string `json:"topRight,omitempty" ct:"dimension,maxlen=20,sec=radius,label=右上圆角" l10n:"-"`
	BottomRight string `json:"bottomRight,omitempty" ct:"dimension,maxlen=20,sec=radius,label=右下圆角" l10n:"-"`
	BottomLeft  string `json:"bottomLeft,omitempty" ct:"dimension,maxlen=20,sec=radius,label=左下圆角" l10n:"-"`
}

func (r RadiusProps) IsEmpty() bool {
	return r.TopLeft == "" && r.TopRight == "" && r.BottomRight == "" && r.BottomLeft == ""
}

// CSS 输出四角简写。空角补 "0"：CSS 的 border-radius 简写按 1~4 个值分配四角，
// 只写 "8px" 等于四角都是 8px —— 只填一个角时必须补足四个值，语义才是「只有这一角」。
func (r RadiusProps) CSS() string {
	if r.IsEmpty() {
		return ""
	}
	corner := func(v string) string {
		if v == "" {
			return "0"
		}
		return v
	}
	return strings.Join([]string{
		corner(r.TopLeft), corner(r.TopRight), corner(r.BottomRight), corner(r.BottomLeft),
	}, " ")
}

// ResponsiveRadius 是三端圆角覆盖，与 ResponsiveSpacing 同构：
// 桌面是基线，平板/手机各自可覆盖；空端不产出声明，靠 CSS 级联继承上一端。
type ResponsiveRadius struct {
	Desktop RadiusProps `json:"desktop,omitempty" ct:"group"`
	Tablet  RadiusProps `json:"tablet,omitempty" ct:"group"`
	Mobile  RadiusProps `json:"mobile,omitempty" ct:"group"`
}

func (r ResponsiveRadius) IsEmpty() bool {
	return r.Desktop.IsEmpty() && r.Tablet.IsEmpty() && r.Mobile.IsEmpty()
}

type HideOn struct {
	Desktop bool `json:"desktop,omitempty" ct:"bool,sec=layout,label=桌面隐藏"`
	Tablet  bool `json:"tablet,omitempty" ct:"bool,sec=layout,label=平板隐藏"`
	Mobile  bool `json:"mobile,omitempty" ct:"bool,sec=layout,label=手机隐藏"`
}

func (h HideOn) IsEmpty() bool {
	return !h.Desktop && !h.Tablet && !h.Mobile
}

var allowedBorderStyle = map[string]bool{
	"solid": true, "dashed": true, "dotted": true, "double": true,
}

func ValidateAdvanced(a *AdvancedProps, nodeID string, ids map[string]bool) (err error) {

	if err = ValidateInteraction(a.Interaction); err != nil {
		return fmt.Errorf("节点 %s: %w", nodeID, err)
	}
	for bp, rs := range map[string]Spacing{
		"desktop": a.Margin.Desktop, "tablet": a.Margin.Tablet, "mobile": a.Margin.Mobile,
	} {
		if err = validateSpacing(fmt.Sprintf("%s 端外边距", bp), rs, true); err != nil {
			return fmt.Errorf("节点 %s: %w", nodeID, err)
		}
	}
	for bp, rs := range map[string]Spacing{
		"desktop": a.Padding.Desktop, "tablet": a.Padding.Tablet, "mobile": a.Padding.Mobile,
	} {
		if err = validateSpacing(fmt.Sprintf("%s 端内边距", bp), rs, false); err != nil {
			return fmt.Errorf("节点 %s: %w", nodeID, err)
		}
	}

	if err := validateGeometry(a); err != nil {
		return fmt.Errorf("节点 %s: %w", nodeID, err)
	}

	if a.AlignSelf != "" {
		if _, ok := alignSelfMap[a.AlignSelf]; !ok {
			return fmt.Errorf("节点 %s: 无效的自身对齐: %q", nodeID, a.AlignSelf)
		}
	}
	if a.FlexGrow != "" && !allowedFlexGrow[a.FlexGrow] {
		return fmt.Errorf("节点 %s: 无效的弹性占比: %q", nodeID, a.FlexGrow)
	}
	if a.FontFamily != "" {
		if _, ok := fontFamilyStackMap[a.FontFamily]; !ok {
			return fmt.Errorf("节点 %s: 无效的字体族: %q", nodeID, a.FontFamily)
		}
	}
	if a.LetterSpacing != "" && (!IsSafeCSSValue(a.LetterSpacing) || len(a.LetterSpacing) > 20) {
		return fmt.Errorf("节点 %s: 无效的字间距: %q", nodeID, a.LetterSpacing)
	}
	for _, item := range []struct {
		name    string
		value   ResponsiveString
		allowed map[string]bool
	}{
		{"网格跨列", a.ColSpan, allowedColSpan},
		{"网格跨行", a.RowSpan, allowedRowSpan},
		{"排列次序", a.Order, allowedChildOrder},
		{"字重", a.FontWeight, allowedFontWeight},
	} {
		for _, v := range item.value.Values() {
			if v != "" && !item.allowed[v] {
				return fmt.Errorf("节点 %s: 无效的%s: %q", nodeID, item.name, v)
			}
		}
	}

	// 边框的三项（粗细 / 线型 / 颜色）在检查器里是三个独立字段，作者只会改其中一项。
	// 缺项不再报错 —— 编译期补默认值（1px / solid），只校验已填的值本身合法。
	// 之前这里是「三项必须同时提供」，于是「只填了颜色」这种中间态直接 422，
	// 作者看到的是「调整颜色直接报错」。
	if !allowedBorderSide[a.Border.Side] {
		return fmt.Errorf("节点 %s: 无效的边框生效边: %q", nodeID, a.Border.Side)
	}
	if a.Border.IsSet() {
		if a.Border.Width != "" && !IsSafeCSSValue(a.Border.Width) {
			return fmt.Errorf("节点 %s: 无效的边框宽度: %q", nodeID, a.Border.Width)
		}
		if a.Border.Color != "" && !IsSafeCSSValue(a.Border.Color) {
			return fmt.Errorf("节点 %s: 无效的边框颜色: %q", nodeID, a.Border.Color)
		}
		if a.Border.Style != "" && !allowedBorderStyle[a.Border.Style] {
			return fmt.Errorf("节点 %s: 无效的边框线型: %q", nodeID, a.Border.Style)
		}
	}

	for device, radius := range map[string]RadiusProps{
		"桌面": a.Radius.Desktop, "平板": a.Radius.Tablet, "手机": a.Radius.Mobile,
	} {
		for name, v := range map[string]string{
			"左上圆角": radius.TopLeft, "右上圆角": radius.TopRight,
			"右下圆角": radius.BottomRight, "左下圆角": radius.BottomLeft,
		} {
			if v != "" && (!IsSafeCSSValue(v) || len(v) > 20) {
				return fmt.Errorf("节点 %s: 无效的%s%s: %q", nodeID, device, name, v)
			}
		}
	}

	for _, value := range []string{a.ShadowX, a.ShadowY, a.ShadowBlur, a.ShadowSpread, a.ShadowColor} {
		if value != "" && !IsSafeCSSValue(value) {
			return fmt.Errorf("节点 %s: 无效的阴影参数: %q", nodeID, value)
		}
	}
	if a.Shadow != "" && a.Shadow != "custom" {
		if _, ok := ShadowPresets[a.Shadow]; !ok {
			return fmt.Errorf("节点 %s: 无效的阴影预设: %q", nodeID, a.Shadow)
		}
	}

	if !allowedSurface[a.Surface] {
		return fmt.Errorf("节点 %s: 无效的表面质感: %q（glass/liquid）", nodeID, a.Surface)
	}

	if a.Border.Gradient != "" {
		if !IsSafeCSSValue(a.Border.Gradient) {
			return fmt.Errorf("节点 %s: 无效的渐变边框: %q", nodeID, a.Border.Gradient)
		}
		if a.Border.Flow && !strings.Contains(a.Border.Gradient, "conic-gradient(") {
			return fmt.Errorf("节点 %s: 边框流动需 conic-gradient 渐变", nodeID)
		}
	}

	if a.TextGradient != "" && !IsSafeCSSValue(a.TextGradient) {
		return fmt.Errorf("节点 %s: 无效的渐变文字: %q", nodeID, a.TextGradient)
	}
	if a.Opacity < 0 || a.Opacity > 100 {
		return fmt.Errorf("节点 %s: 不透明度必须在 0~100 之间: %d", nodeID, a.Opacity)
	}
	if a.Rotate != "" {
		if err = validateRotateAngle(a.Rotate); err != nil {
			return fmt.Errorf("节点 %s: %w", nodeID, err)
		}
	}
	if a.ZIndex < -zIndexLimit || a.ZIndex > zIndexLimit {
		return fmt.Errorf("节点 %s: z-index 必须在 [-%d, %d] 之间: %d", nodeID, zIndexLimit, zIndexLimit, a.ZIndex)
	}
	if a.HueRotate < -hueRotateLimit || a.HueRotate > hueRotateLimit {
		return fmt.Errorf("节点 %s: 色相偏移必须在 [-%d, %d] 度之间: %d", nodeID, hueRotateLimit, hueRotateLimit, a.HueRotate)
	}

	// 自定义 CSS：只允许声明，不允许选择器 —— 作用域由编译端限定到本节点，
	// 作者写不了全局规则，也就改不坏别的组件或整页。
	if a.CustomCSS != "" && !IsSafeCSSDecls(a.CustomCSS) {
		return fmt.Errorf("节点 %s: 自定义 CSS 非法: %q", nodeID, a.CustomCSS)
	}
	// 工作流只校验结构；目标节点解析是页面级的事（见 ValidateWorkflowTargets）：
	// 这里的 ids 只装了「已经校验过的节点」，前向引用会被误判成缺失。
	if err = ValidateWorkflow(a.Workflow, nodeID); err != nil {
		return err
	}
	if err = ValidateSyncConfig(SyncConfig{Group: a.SyncGroup, Role: a.SyncRole}, nodeID); err != nil {
		return err
	}
	return nil
}

// CompileAdvanced 把高级属性编成节点级覆写 CSS（进入最高优先级层 @layer sky-local）。
// 共享控件（sky-base.controls）、组件基底（sky-base）及自动/主题容器查询（sky-auto / sky-theme）
// 均位于更低层级，作者在检查器调的外距、内距、边框、层级与自定义 CSS 因此恒定胜出。
// 不再返回额外类名 / 自定义 ID —— 那两个字段（CSS 类 / CSS ID）已删除。
func CompileAdvanced(nodeID string, a *AdvancedProps, b *CSSBuckets) {
	sel := "." + NodeClass(nodeID)

	var desktop, tablet, mobile []string

	appendSpacing := func(prop string, s Spacing) {
		set := 0
		for _, v := range []string{s.Top, s.Right, s.Bottom, s.Left} {
			if v != "" {
				set++
			}
		}
		switch set {
		case 0:
		case 4:
			desktop = append(desktop, prop+": "+s.CSS())
		default:
			if s.Top != "" {
				desktop = append(desktop, prop+"-top: "+s.Top)
			}
			if s.Right != "" {
				desktop = append(desktop, prop+"-right: "+s.Right)
			}
			if s.Bottom != "" {
				desktop = append(desktop, prop+"-bottom: "+s.Bottom)
			}
			if s.Left != "" {
				desktop = append(desktop, prop+"-left: "+s.Left)
			}
		}
	}
	appendSpacing("margin", a.Margin.Desktop)
	if v := a.Margin.Tablet; !v.IsEmpty() {
		tablet = append(tablet, spacingDecls("margin", v)...)
	}
	if v := a.Margin.Mobile; !v.IsEmpty() {
		mobile = append(mobile, spacingDecls("margin", v)...)
	}
	appendSpacing("padding", a.Padding.Desktop)
	if v := a.Padding.Tablet; !v.IsEmpty() {
		tablet = append(tablet, spacingDecls("padding", v)...)
	}
	if v := a.Padding.Mobile; !v.IsEmpty() {
		mobile = append(mobile, spacingDecls("padding", v)...)
	}

	geometry := geometryDeclarations(a)
	desktop = append(desktop, geometry[0]...)
	tablet = append(tablet, geometry[1]...)
	mobile = append(mobile, geometry[2]...)

	// 覆盖层：用 ::before 铺满节点，不挡点击、排在内容下方（z-index:-1）。
	// ::after 已被渐变边框占用，两者互不冲突。渐变边框那段会按需补 position:relative，
	// 这里同样在有覆盖层值时补定位上下文，作者显式选了定位则以作者为准。
	for i, bp := range []string{BreakpointDesktop, BreakpointTablet, BreakpointMobile} {
		v := a.Overlay.Values()[i]
		if v == "" || !isSafeColorValue(v) {
			continue
		}
		b.AddLocal(bp, sel+"::before", []string{
			"content: \"\"", "position: absolute", "inset: 0",
			"background: " + v, "pointer-events: none", "z-index: 0",
		})
		if a.Position.Values()[i] == "" {
			switch bp {
			case BreakpointDesktop:
				desktop = append(desktop, "position: relative")
			case BreakpointTablet:
				tablet = append(tablet, "position: relative")
			case BreakpointMobile:
				mobile = append(mobile, "position: relative")
			}
		}
	}

	if a.AlignSelf != "" && a.AlignSelf != "auto" {
		desktop = append(desktop, "align-self: "+alignSelfMap[a.AlignSelf])
	}
	if a.FlexGrow != "" && allowedFlexGrow[a.FlexGrow] {
		desktop = append(desktop, "flex-grow: "+a.FlexGrow)
	}
	if stack, ok := fontFamilyStackMap[a.FontFamily]; ok {
		desktop = append(desktop, "font-family: "+stack)
	}
	if a.LetterSpacing != "" {
		desktop = append(desktop, "letter-spacing: "+a.LetterSpacing)
	}
	appendPerDevice := func(r ResponsiveString, format func(string) string) {
		for idx, v := range r.Values() {
			if v == "" {
				continue
			}
			decl := format(v)
			if decl == "" {
				continue
			}
			switch idx {
			case 0:
				desktop = append(desktop, decl)
			case 1:
				tablet = append(tablet, decl)
			case 2:
				mobile = append(mobile, decl)
			}
		}
	}
	appendPerDevice(a.ColSpan, func(v string) string {
		if v == "full" {
			return "grid-column: 1 / -1"
		}
		if allowedColSpan[v] {
			return "grid-column: span " + v
		}
		return ""
	})
	appendPerDevice(a.RowSpan, func(v string) string {
		if allowedRowSpan[v] {
			return "grid-row: span " + v
		}
		return ""
	})
	appendPerDevice(a.Order, func(v string) string {
		if allowedChildOrder[v] {
			return "order: " + v
		}
		return ""
	})
	appendPerDevice(a.FontWeight, func(v string) string {
		if allowedFontWeight[v] {
			return "font-weight: " + v
		}
		return ""
	})

	// 渐变与纯色边框互斥：渐变非空时以渐变为准（宽度作环宽），不再输出 border，
	// 否则规范要求 border-image 才能盖住 border —— 而 border-image 在折叠表格上不渲染。
	if a.Border.IsSet() && a.Border.Gradient == "" {
		// 缺项补默认：只填颜色时得到 1px solid <color>，与作者的意图一致
		// （他要的是「这个颜色的边框」，不是「三项都填全才生效」）。
		width, style, color := a.Border.Width, a.Border.Style, a.Border.Color
		if width == "" {
			width = "var(--sky-border-width, 1px)"
		}
		if style == "" {
			style = "solid"
		}
		if color == "" {
			color = "currentColor"
		}
		bDecl := width + " " + style + " " + color
		switch a.Border.Side {
		case "top", "right", "bottom", "left":
			desktop = append(desktop, "border-"+a.Border.Side+": "+bDecl)
		case "x":
			desktop = append(desktop, "border-left: "+bDecl, "border-right: "+bDecl)
		case "y":
			desktop = append(desktop, "border-top: "+bDecl, "border-bottom: "+bDecl)
		default:
			desktop = append(desktop, "border: "+bDecl)
		}
	}
	// 三端圆角各落各的桶：空端不出声明，由 CSS 级联继承上一端。
	if v := a.Radius.Desktop.CSS(); v != "" {
		desktop = append(desktop, "border-radius: "+v)
	}
	if v := a.Radius.Tablet.CSS(); v != "" {
		tablet = append(tablet, "border-radius: "+v)
	}
	if v := a.Radius.Mobile.CSS(); v != "" {
		mobile = append(mobile, "border-radius: "+v)
	}

	if a.Border.Gradient != "" {
		// 环画在 ::after 上（mask 相减），元素自身不参与 —— 表格、圆角、作者背景都不受影响。
		// ::before 已被容器 overlay 占用，所以用 ::after。
		// 渐变环需要本元素作为定位上下文，所以默认补 position: relative；但作者在「布局」
		// 页签里显式选了定位时以作者为准 —— 覆盖成 relative 会破坏 fixed/sticky/absolute。
		if a.Position.Desktop == "" {
			desktop = append(desktop, "position: relative")
		}
		b.AddLocal(BreakpointDesktop, sel+"::after", GradientBorderDecls(a.Border.Width, a.Border.Gradient, a.Border.Flow))
		if a.Border.Flow {
			b.NeedKeyframes("sky-border-flow")
			b.AddKeyframes("sky-border-flow-angle", BorderFlowAngleProperty)
		}
	}

	if a.Shadow == "custom" {
		desktop = append(desktop, "box-shadow: "+strings.Join([]string{
			cmp.Or(a.ShadowX, "0"), cmp.Or(a.ShadowY, "4px"),
			cmp.Or(a.ShadowBlur, "12px"), cmp.Or(a.ShadowSpread, "0"),
			cmp.Or(a.ShadowColor, "rgba(0,0,0,.12)"),
		}, " "))
	} else if v, ok := ShadowPresets[a.Shadow]; a.Shadow != "" && ok {
		if a.Shadow != "neon" && a.Shadow != "hard" {
			v = "var(--sky-shadow-" + a.Shadow + ", " + v + ")"
		}
		desktop = append(desktop, "box-shadow: "+v)
	}

	CompileSurface(sel, a.Surface, b)

	if a.TextGradient != "" {
		desktop = append(desktop, TextGradientDecls(a.TextGradient)...)
	}
	if a.Opacity > 0 && a.Opacity < 100 {
		desktop = append(desktop, fmt.Sprintf("opacity: %s", strconv.FormatFloat(float64(a.Opacity)/100, 'f', 2, 64)))
	}
	if a.Rotate != "" {
		desktop = append(desktop, "rotate: "+strings.TrimSpace(a.Rotate))
	}

	if a.HueRotate != 0 {
		desktop = append(desktop, fmt.Sprintf("filter: hue-rotate(%ddeg)", a.HueRotate))
	}
	if a.ZIndex != 0 {
		desktop = append(desktop, fmt.Sprintf("z-index: %d", a.ZIndex))
	} else if a.Interaction.Sticky {
		// 隐式吸顶兜底留在 @layer sky-base，既给组件补上默认值 30，又让容器内部浮层开启时的
		// `:has(...)` 层级抬升规则（同层更高特异度）与作者显式 ZIndex（sky-local）能干净胜出。
		b.Add(BreakpointDesktop, sel, []string{"z-index: var(--sky-z-sticky, 30)"})
	}

	tablet = append(tablet, parseResponsiveDecls(a.TabletCSS)...)
	mobile = append(mobile, parseResponsiveDecls(a.MobileCSS)...)

	// 自定义 CSS 放桌面桶的最后：同权重时作者显式写的声明覆盖上面的预设，
	// 这正是「我要微调这个组件」的预期。作用域就是本节点的 sel，写不出全局规则。
	if a.CustomCSS != "" {
		desktop = append(desktop, parseResponsiveDecls(a.CustomCSS)...)
	}

	// 交互定位是基底，显式公共几何（含端级覆盖）具有最终定位权威，统落 @layer sky-local。
	CompileInteraction(sel, a.Interaction, b)
	b.AddLocal(BreakpointDesktop, sel, desktop)
	b.AddLocal(BreakpointTablet, sel, tablet)
	b.AddLocal(BreakpointMobile, sel, mobile)

	if a.HideOn.Desktop {
		b.addLocalViewportOnly(BreakpointDesktop, sel, []string{"display: none"})
	}
	if a.HideOn.Tablet {
		b.addLocalViewportOnly(BreakpointTablet, sel, []string{"display: none"})
	}
	if a.HideOn.Mobile {
		b.addLocalViewportOnly(BreakpointMobile, sel, []string{"display: none"})
	}

}

func spacingDecls(prop string, s Spacing) (decls []string) {
	if s.Top != "" {
		decls = append(decls, prop+"-top: "+s.Top)
	}
	if s.Right != "" {
		decls = append(decls, prop+"-right: "+s.Right)
	}
	if s.Bottom != "" {
		decls = append(decls, prop+"-bottom: "+s.Bottom)
	}
	if s.Left != "" {
		decls = append(decls, prop+"-left: "+s.Left)
	}
	return decls
}

func validateRotateAngle(v string) error {
	s := strings.TrimSpace(v)
	m := rotateAngleRe.FindStringSubmatch(s)
	if m == nil {
		return fmt.Errorf("无效的旋转角度（示例: -1.5deg / 0.25turn）: %q", v)
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return fmt.Errorf("无效的旋转角度: %q", v)
	}
	switch m[2] {
	case "deg":
		if n < -360 || n > 360 {
			return fmt.Errorf("旋转角度须在 -360deg~360deg 之间: %q", v)
		}
	case "grad":
		if n < -400 || n > 400 {
			return fmt.Errorf("旋转角度须在 -400grad~400grad 之间: %q", v)
		}
	case "rad":
		if n < -6.2832 || n > 6.2832 {
			return fmt.Errorf("旋转角度须在 -2π~2π rad 之间: %q", v)
		}
	case "turn":
		if n < -1 || n > 1 {
			return fmt.Errorf("旋转角度须在 -1turn~1turn 之间: %q", v)
		}
	}
	return nil
}
