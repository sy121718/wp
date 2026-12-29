// Package infoboxcarousel 提供「信息框轮播」——多张信息卡横向滑动。每张卡片可配
// 图标区（无 / 图标 / 背景图 / 编号文字）、标题、副标题、描述、按钮与链接，
// 视觉形状对齐 Woodmart 的 infobox-carousel：图标区 + 文本区 + 按钮。
//
// 滑动行为不另写脚本：本组件输出的 DOM 结构（[data-slider] / [data-track] /
// .sky-slide / [data-prev] / [data-next] / .sky-slider-dot）与 core.slider 完全一致，
// 直接命中 slider 包已登记的 enhance block（Feats: data-slider），构建期按属性特征
// 注入同一份脚本。因此这里**不调用 RegisterEnhanceBlock** —— 注册同名 Fn 会撞上
// core 的去重 panic（enhance_registry.go:38-46），复制一份源码则会让页面里出现两份
// 轮播实现。每屏张数与间距由 CSS 的 flex-basis / padding 表达，脚本不读这两个值。
package infoboxcarousel

import (
	_ "embed"
	"fmt"
	"strconv"

	"go_wp/pkg/builder/core"
)

const Type = "core.infoboxcarousel"

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"icon": "sky-ifc-icon", "title": "sky-ifc-title", "subtitle": "sky-ifc-subtitle", "text": "sky-ifc-text", "button": "sky-ifc-btn"})
	core.RegisterTemplate("infoboxcarousel", infoboxCarouselTemplate)
}

// 图标区四档。none 不产出图标区；icon 出顶部小图标；background 用整卡背景图；
// number 出编号文字（如 "01."）。
const (
	VisualNone       = "none"
	VisualIcon       = "icon"
	VisualBackground = "background"
	VisualNumber     = "number"
)

// 箭头形态 / 位置、圆点形态：与 core.slider 同一套取值域与变量名。
const (
	ArrowSolid   = "solid"
	ArrowSquare  = "square"
	ArrowGhost   = "ghost"
	ArrowOutline = "outline"
)

const (
	ArrowInside  = "inside"
	ArrowOutside = "outside"
)

const (
	DotShapeRound = "dot"
	DotShapeBar   = "bar"
)

const (
	defaultPerView = 3
	maxPerView     = 4
	defaultOverlay = 35

	// autoplaySeconds 是「自动播放」开关打开后的翻页间隔。契约里 Autoplay 是 bool，
	// 而 enhance.js 读的是数字秒数（parseFloat(dataset.autoplay)），所以这里补一个
	// 不催促的固定间隔，而不是把开关伪装成数字字段。
	autoplaySeconds = 5
)

// Item 是重复项。切片本身没有 ct tag：parseControls 只展开结构体与 ct:"group"，
// 不递归切片元素（与 core.gallery / core.imagecarousel 的 items 同一处境），
// 字段标签由编辑器的重复项面板渲染。这里保留与单卡组件同形的 ct tag 作为字段契约，
// 其中 media 控件是真实入口（媒体库选择）。
type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	VisualType string `json:"visualType,omitempty" ct:"select,none=不显示,icon=图标,background=背景图,number=编号文字,default=number,sec=content,label=图标区" l10n:"-"`

	Image string `json:"image,omitempty" ct:"media,sec=content,label=图片" l10n:"-"`

	IconText string `json:"iconText,omitempty" ct:"text,maxlen=20,placeholder=01.,help=编号文字模式显示，如 01.，sec=content,label=编号文字" l10n:"plain"`

	Overlay int `json:"overlay,omitempty" ct:"slider,min=0,max=100,step=5,default=35,help=仅背景图模式生效，数值越大背景越暗、文字越清晰；0 按默认 35 处理,sec=style,label=遮罩浓度"`

	Title string `json:"title,omitempty" ct:"text,maxlen=120,sec=content,label=标题" l10n:"text"`

	Subtitle string `json:"subtitle,omitempty" ct:"text,maxlen=200,sec=content,label=副标题" l10n:"text,maxRunes=200"`

	Content string `json:"content,omitempty" ct:"text,maxlen=1000,help=支持换行，按纯文本渲染,sec=content,label=描述" l10n:"text,maxRunes=1000"`

	ButtonText string `json:"buttonText,omitempty" ct:"text,maxlen=40,sec=content,label=按钮文字" l10n:"text"`

	Link string `json:"link,omitempty" ct:"url,placeholder=https://example.com,help=没有按钮文字时整张卡片可点,sec=content,label=链接" l10n:"-"`

	LinkTarget string `json:"linkTarget,omitempty" ct:"select,_self=当前窗口,_blank=新窗口,default=_self,sec=content,label=打开方式" l10n:"-"`
}

type Props struct {
	// Items 是用户内容：切片结构体不在 parseControls 的展开范围里，控件由重复项
	// 面板渲染。DefaultProps 给三张卡（三种图标区各一），拖进画布即可看到效果。
	Items []Item `json:"items,omitempty"`

	DisplayMode string `json:"displayMode,omitempty" ct:"select,carousel=横向轮播(Carousel),grid=多列网格(Grid),default=carousel,sec=layout,label=排列形态" l10n:"-"`

	PerView int `json:"perView,omitempty" ct:"slider,min=1,max=4,step=1,unit=张,sec=layout,label=桌面列数/每屏张数"`

	PerViewTablet int `json:"perViewTablet,omitempty" ct:"slider,min=0,max=4,step=1,unit=张,sec=layout,label=平板列数/每屏张数(0=自动)"`

	PerViewMobile int `json:"perViewMobile,omitempty" ct:"slider,min=0,max=2,step=1,unit=张,sec=layout,label=手机列数/每屏张数(0=1)"`

	Autoplay bool `json:"autoplay,omitempty" ct:"bool,sec=content,label=自动播放,showif=displayMode:carousel"`

	ShowArrows bool `json:"showArrows,omitempty" ct:"bool,sec=content,label=显示箭头,showif=displayMode:carousel"`

	ShowDots bool `json:"showDots,omitempty" ct:"bool,sec=content,label=显示圆点,showif=displayMode:carousel"`

	Loop bool `json:"loop,omitempty" ct:"bool,sec=content,label=循环播放,showif=displayMode:carousel"`

	Gap int `json:"gap,omitempty" ct:"slider,min=0,max=80,step=4,unit=px,sec=layout,label=卡片间距"`

	CardBg          string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色" l10n:"-"`
	CardBorderColor string `json:"cardBorderColor,omitempty" ct:"color,maxlen=200,sec=style,label=卡片边框色" l10n:"-"`
	CardRadius      string `json:"cardRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`
	CardPadding     string `json:"cardPadding,omitempty" ct:"margin,maxlen=30,sec=style,label=卡片内边距" l10n:"-"`
	TextAlign       string `json:"textAlign,omitempty" ct:"select,=居中(默认),left=左对齐,right=右对齐,sec=style,label=卡片内容对齐" l10n:"-"`
	TitleColor      string `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色" l10n:"-"`
	TextColor       string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=描述文字色" l10n:"-"`
	NumberColor     string `json:"numberColor,omitempty" ct:"color,maxlen=200,sec=style,label=编号/强调色" l10n:"-"`
	BtnBg           string `json:"btnBg,omitempty" ct:"color,maxlen=200,sec=style,label=按钮背景色" l10n:"-"`
	BtnColor        string `json:"btnColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮文字色" l10n:"-"`

	// 箭头与圆点样式：与 core.slider 完全同形的一组字段，变量名统一 --sky-slider-*。
	// 零值一律视为「未设置」：声明整条省略，由消费端 var() 的第二个参数兜底，
	// 所以 Palette().DefaultProps 不写这些键 —— 默认值只有一处来源。
	ArrowSize int `json:"arrowSize,omitempty" ct:"slider,min=8,max=80,default=40,sec=arrow,label=箭头尺寸(px)"`

	ArrowStyle string `json:"arrowStyle,omitempty" ct:"select,solid=实心圆,square=方形,ghost=纯图标,outline=描边,default=solid,sec=arrow,label=箭头样式" l10n:"-"`

	ArrowBg string `json:"arrowBg,omitempty" ct:"color,maxlen=100,sec=arrow,label=箭头底色" l10n:"-"`

	ArrowColor string `json:"arrowColor,omitempty" ct:"color,maxlen=100,sec=arrow,label=箭头颜色" l10n:"-"`

	ArrowRadius int `json:"arrowRadius,omitempty" ct:"slider,min=0,max=50,default=50,sec=arrow,label=箭头圆角(%)"`

	ArrowPosition string `json:"arrowPosition,omitempty" ct:"select,inside=压在图上,outside=容器外两侧,default=inside,sec=arrow,label=箭头位置" l10n:"-"`

	// 箭头图标：空值沿用 chevron-left / chevron-right（存量文档产物不变），
	// 非空必须命中内置图标库（ValidateSelf 校验）。
	ArrowPrevIcon string `json:"arrowPrevIcon,omitempty" ct:"icon,sec=arrow,label=上一张图标" l10n:"-"`

	ArrowNextIcon string `json:"arrowNextIcon,omitempty" ct:"icon,sec=arrow,label=下一张图标" l10n:"-"`

	DotStyle string `json:"dotStyle,omitempty" ct:"select,dot=圆点,bar=短横线,default=dot,sec=dot,label=圆点样式" l10n:"-"`

	DotSize int `json:"dotSize,omitempty" ct:"slider,min=4,max=16,default=8,sec=dot,label=圆点尺寸(px)"`

	DotColor string `json:"dotColor,omitempty" ct:"color,maxlen=100,sec=dot,label=圆点颜色" l10n:"-"`

	DotActiveColor string `json:"dotActiveColor,omitempty" ct:"color,maxlen=100,sec=dot,label=圆点选中颜色" l10n:"-"`

	DotGap int `json:"dotGap,omitempty" ct:"slider,min=2,max=24,default=8,sec=dot,label=圆点间距(px)"`

	// 圆点图标：空值保留 DotStyle 的形状；非空每颗圆点渲染这个 svg（currentColor 跟随配色）。
	DotIcon string `json:"dotIcon,omitempty" ct:"icon,sec=dot,label=圆点图标" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "信息框轮播",
		Hint:            "多张信息卡横向滑动",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items": []any{
				map[string]any{
					"visualType": VisualNumber,
					"iconText":   "01.",
					"title":      "全程陪跑",
					"subtitle":   "服务流程",
					"content":    "从需求梳理到上线复盘，每个环节都有专人对接。",
					"buttonText": "了解详情",
					"link":       "/about",
				},
				map[string]any{
					"visualType": VisualIcon,
					"image":      "/static/img/arc-sample-1.svg",
					"title":      "快速交付",
					"subtitle":   "交付节奏",
					"content":    "标准模板加组件化拼装，常规页面按天交付。",
				},
				map[string]any{
					"visualType": VisualBackground,
					"image":      "/static/img/arc-sample-2.svg",
					"overlay":    defaultOverlay,
					"title":      "随手可改",
					"subtitle":   "编辑体验",
					"content":    "画布上直接改文字，改完即发布，不必等开发排期。",
					"buttonText": "开始搭建",
					"link":       "/start",
				},
			},
			"perView":    defaultPerView,
			"showArrows": true,
			"showDots":   true,
			"gap":        24,
		},
		ContentKeys:   []string{"items"},
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 信息框轮播至少需要一张卡片", core.ErrIncompleteNode)
	}
	for i := range p.Items {
		it := &p.Items[i]
		n := i + 1

		switch it.VisualType {
		case "", VisualNone, VisualIcon, VisualBackground, VisualNumber:
		default:
			return fmt.Errorf("第 %d 张卡片的图标区类型无效: %q", n, it.VisualType)
		}
		if it.Image != "" && !core.IsSafeURL(it.Image) {
			return fmt.Errorf("第 %d 张卡片的图片地址无效: %q", n, it.Image)
		}
		if it.Link != "" && !core.IsSafeURL(it.Link) {
			return fmt.Errorf("第 %d 张卡片的链接无效: %q", n, it.Link)
		}
		switch it.LinkTarget {
		case "", "_self", "_blank":
		default:
			return fmt.Errorf("第 %d 张卡片的打开方式无效: %q", n, it.LinkTarget)
		}
		if it.Overlay < 0 || it.Overlay > 100 {
			return fmt.Errorf("第 %d 张卡片的遮罩浓度需在 0~100 之间: %d", n, it.Overlay)
		}
		// 切片字段没有 ct 声明的长度门禁，上限在这里兜住。
		for _, f := range []struct {
			name string
			val  string
			max  int
		}{
			{"标题", it.Title, 120},
			{"副标题", it.Subtitle, 200},
			{"描述", it.Content, 1000},
			{"按钮文字", it.ButtonText, 40},
			{"编号文字", it.IconText, 20},
		} {
			if len([]rune(f.val)) > f.max {
				return fmt.Errorf("第 %d 张卡片的%s过长（上限 %d 字符）", n, f.name, f.max)
			}
		}
	}

	if p.PerView < 0 || p.PerView > maxPerView {
		return fmt.Errorf("每屏卡片数需在 0~%d 之间: %d", maxPerView, p.PerView)
	}
	if p.PerViewTablet < 0 || p.PerViewTablet > maxPerView {
		return fmt.Errorf("平板卡片数需在 0~%d 之间: %d", maxPerView, p.PerViewTablet)
	}
	if p.PerViewMobile < 0 || p.PerViewMobile > 2 {
		return fmt.Errorf("手机卡片数需在 0~2 之间: %d", p.PerViewMobile)
	}
	if p.Gap < 0 || p.Gap > 80 {
		return fmt.Errorf("卡片间距需在 0~80px 之间: %d", p.Gap)
	}

	// 箭头/圆点样式：范围与枚举与 core.slider 一致，零值表示未设置。
	if p.ArrowSize != 0 && (p.ArrowSize < 8 || p.ArrowSize > 80) {
		return fmt.Errorf("箭头尺寸需在 8~80 之间: %d", p.ArrowSize)
	}
	if err := core.RequireIconNames(nodeID, "arrowPrevIcon", p.ArrowPrevIcon, "arrowNextIcon", p.ArrowNextIcon, "dotIcon", p.DotIcon); err != nil {
		return err
	}
	switch p.ArrowStyle {
	case "", ArrowSolid, ArrowSquare, ArrowGhost, ArrowOutline:
	default:
		return fmt.Errorf("箭头样式只支持 solid / square / ghost / outline: %q", p.ArrowStyle)
	}
	switch p.ArrowPosition {
	case "", ArrowInside, ArrowOutside:
	default:
		return fmt.Errorf("箭头位置只支持 inside / outside: %q", p.ArrowPosition)
	}
	if p.ArrowRadius < 0 || p.ArrowRadius > 50 {
		return fmt.Errorf("箭头圆角需在 0~50 之间: %d", p.ArrowRadius)
	}
	switch p.DotStyle {
	case "", DotShapeRound, DotShapeBar:
	default:
		return fmt.Errorf("圆点样式只支持 dot / bar: %q", p.DotStyle)
	}
	if p.DotSize != 0 && (p.DotSize < 4 || p.DotSize > 16) {
		return fmt.Errorf("圆点尺寸需在 4~16 之间: %d", p.DotSize)
	}
	if p.DotGap != 0 && (p.DotGap < 2 || p.DotGap > 24) {
		return fmt.Errorf("圆点间距需在 2~24 之间: %d", p.DotGap)
	}
	for _, c := range []struct{ name, val string }{
		{"箭头底色", p.ArrowBg},
		{"箭头颜色", p.ArrowColor},
		{"圆点颜色", p.DotColor},
		{"圆点选中颜色", p.DotActiveColor},
	} {
		if c.val != "" && !core.IsSafeCSSValue(c.val) {
			return fmt.Errorf("%s 含不安全字符: %q", c.name, c.val)
		}
	}
	return nil
}

// pxOrEmpty 把 0 当「未设置」：尺寸类字段的零值不该产出 0px，而应让 CSS 兜底。
func pxOrEmpty(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n) + "px"
}

// percentOrEmpty 同理，圆角按百分比表达（50% 即正圆）；
// 0 视为「未设置」，需要直角用 ArrowStyle=square。
func percentOrEmpty(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n) + "%"
}

func arrowStyleOf(v string) string {
	if v == "" {
		return ArrowSolid
	}
	return v
}

func arrowPositionOf(v string) string {
	if v == "" {
		return ArrowInside
	}
	return v
}

func dotStyleOf(v string) string {
	if v == "" {
		return DotShapeRound
	}
	return v
}

//go:embed infoboxcarousel.css
var infoboxCarouselCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	perView := p.PerView
	if perView <= 0 {
		perView = defaultPerView
	}
	if perView > maxPerView {
		perView = maxPerView
	}
	tabletPerView := p.PerViewTablet
	if tabletPerView <= 0 {
		tabletPerView = perView
		if tabletPerView > 2 {
			tabletPerView = 2
		}
	}
	mobilePerView := p.PerViewMobile
	if mobilePerView <= 0 {
		mobilePerView = 1
	}
	gap := p.Gap
	if gap < 0 {
		gap = 0
	}
	cardItemsAlign := ""
	switch p.TextAlign {
	case "left":
		cardItemsAlign = "flex-start"
	case "right":
		cardItemsAlign = "flex-end"
	}

	vars := map[string]string{
		"gap":          strconv.Itoa(gap) + "px",
		"slideDesktop": slideW(perView),
		"slideTablet":  slideW(tabletPerView),
		"slideMobile":  slideW(mobilePerView),
		"gridMode":     core.BoolVar(p.DisplayMode == "grid"),
		"colsDesktop":  strconv.Itoa(perView),
		"colsTablet":   strconv.Itoa(tabletPerView),
		"colsMobile":   strconv.Itoa(mobilePerView),

		"cardBg":         p.CardBg,
		"cardBorder":     p.CardBorderColor,
		"cardRadius":     p.CardRadius,
		"cardPadding":    p.CardPadding,
		"textAlign":      p.TextAlign,
		"cardItemsAlign": cardItemsAlign,
		"titleColor":     p.TitleColor,
		"textColor":      p.TextColor,
		"numberColor":    p.NumberColor,
		"btnBg":          p.BtnBg,
		"btnColor":       p.BtnColor,

		"arrowSize":   pxOrEmpty(p.ArrowSize),
		"arrowRadius": percentOrEmpty(p.ArrowRadius),
		"arrowBg":     p.ArrowBg,
		"arrowColor":  p.ArrowColor,
		// 底色填成透明 = 不要底盘：CSS 据此把边框和阴影一起收掉。
		"arrowBgTransparent": core.BoolVar(core.IsTransparentColor(p.ArrowBg)),

		"arrowSquare":  core.BoolVar(arrowStyleOf(p.ArrowStyle) == ArrowSquare),
		"arrowGhost":   core.BoolVar(arrowStyleOf(p.ArrowStyle) == ArrowGhost),
		"arrowOutline": core.BoolVar(arrowStyleOf(p.ArrowStyle) == ArrowOutline),
		"arrowOutside": core.BoolVar(arrowPositionOf(p.ArrowPosition) == ArrowOutside),

		"dotSize":        pxOrEmpty(p.DotSize),
		"dotGap":         pxOrEmpty(p.DotGap),
		"dotColor":       p.DotColor,
		"dotActiveColor": p.DotActiveColor,
		"dotBar":         core.BoolVar(dotStyleOf(p.DotStyle) == DotShapeBar),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, infoboxCarouselCSS, vars); err != nil {
		core.ReportCSSCompileFailure("infoboxcarousel", err)
	}
}

// slideW 把每屏张数换算成 flex-basis 百分比。
func slideW(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.FormatFloat(100.0/float64(n), 'f', 4, 64) + "%"
}

//go:embed infoboxcarousel.html
var infoboxCarouselTemplate string
