package slider

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

//go:embed assets/enhance.js
var enhanceJS string

const Type = "core.slider"

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("slider", sliderTemplate)
	core.RegisterTemplate("slider_pagination", sliderPaginationTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initSliders"},
		Feats:         []string{"data-slider"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"perView": map[string]any{
				"desktop": 1,
			},
			"autoplay":   0,
			"showArrows": true,
			"showDots":   true,
		},
		DisplayName: "轮播",
		Hint:        "多屏滑动（可嵌套）",
	}
}

// 箭头形态。solid 是基础样式本身，其余三种在样式源里各产出一段覆盖规则。
const (
	ArrowSolid   = "solid"
	ArrowSquare  = "square"
	ArrowGhost   = "ghost"
	ArrowOutline = "outline"
)

// 箭头位置：压在图上、贴到容器边界之外、或收到底部控制栏右侧。
const (
	ArrowInside  = "inside"
	ArrowOutside = "outside"
	ArrowBottom  = "bottom"
)

// 圆点位置独立于箭头位置，未设置时放在内容下方。
const (
	DotInside  = "inside"
	DotOutside = "outside"
)

// 圆点形态：圆点、短横线或连续进度条。
const (
	DotShapeRound    = "dot"
	DotShapeBar      = "bar"
	DotShapeProgress = "progress"
)

type PerView struct {
	Desktop int `json:"desktop,omitempty"`
	Tablet  int `json:"tablet,omitempty"`
	Mobile  int `json:"mobile,omitempty"`
}

type Props struct {
	PerView PerView `json:"perView,omitempty"`

	Autoplay float64 `json:"autoplay,omitempty" ct:"number,sec=content,label=自动播放间隔(s)"`

	ShowArrows bool `json:"showArrows,omitempty" ct:"bool,sec=content,label=显示箭头"`

	HideArrowsMobile bool `json:"hideArrowsMobile,omitempty" ct:"bool,sec=arrow,label=手机隐藏箭头"`

	ShowDots bool `json:"showDots,omitempty" ct:"bool,sec=content,label=显示圆点"`

	Loop bool `json:"loop,omitempty" ct:"bool,sec=content,label=循环播放"`

	Gap string `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=content,label=间距" l10n:"-"`

	Peek string `json:"peek,omitempty" ct:"dimension,maxlen=20,sec=content,label=右侧露边宽度" l10n:"-"`

	// 箭头样式：零值一律视为「未设置」，由 slider.css 里 var() 的第二个参数兜底，
	// 所以 Palette 的 DefaultProps 不写这些键 —— 少一处默认值就有两个来源。
	ArrowSize int `json:"arrowSize,omitempty" ct:"slider,min=8,max=80,default=40,sec=arrow,label=箭头尺寸(px)"`

	ArrowStyle string `json:"arrowStyle,omitempty" ct:"select,solid=实心圆,square=方形,ghost=纯图标,outline=描边,default=solid,sec=arrow,label=箭头样式" l10n:"-"`

	ArrowBg string `json:"arrowBg,omitempty" ct:"color,maxlen=100,sec=arrow,label=箭头底色" l10n:"-"`

	ArrowColor string `json:"arrowColor,omitempty" ct:"color,maxlen=100,sec=arrow,label=箭头颜色" l10n:"-"`

	ArrowRadius int `json:"arrowRadius,omitempty" ct:"slider,min=0,max=50,default=50,sec=arrow,label=箭头圆角(%)"`

	ArrowPosition string `json:"arrowPosition,omitempty" ct:"select,inside=压在图上,outside=容器外两侧,bottom=底部右侧,default=inside,sec=arrow,label=箭头位置" l10n:"-"`

	// 箭头图标：空值沿用基座图标的 chevron-left / chevron-right（存量文档产物不变）；
	// 非空必须命中内置图标库，认不出的名字在 ValidateSelf 里报错。
	ArrowPrevIcon string `json:"arrowPrevIcon,omitempty" ct:"icon,sec=arrow,label=上一张图标" l10n:"-"`

	ArrowNextIcon string `json:"arrowNextIcon,omitempty" ct:"icon,sec=arrow,label=下一张图标" l10n:"-"`

	DotStyle string `json:"dotStyle,omitempty" ct:"select,dot=圆点,bar=短横线,progress=连续进度条,default=dot,sec=dot,label=圆点样式" l10n:"-"`

	DotPosition string `json:"dotPosition,omitempty" ct:"select,outside=内容下方,inside=内容内部,default=outside,sec=dot,label=圆点位置" l10n:"-"`

	DotContainerBg string `json:"dotContainerBg,omitempty" ct:"color,maxlen=100,sec=dot,label=圆点容器底色" l10n:"-"`

	DotContainerRadius string `json:"dotContainerRadius,omitempty" ct:"dimension,maxlen=20,sec=dot,label=圆点容器圆角" l10n:"-"`

	DotContainerPadding string `json:"dotContainerPadding,omitempty" ct:"text,maxlen=40,sec=dot,label=圆点容器内距" l10n:"-"`

	DotOffset string `json:"dotOffset,omitempty" ct:"dimension,maxlen=20,showif=dotPosition:inside,sec=dot,label=圆点底部距离" l10n:"-"`

	DotSize int `json:"dotSize,omitempty" ct:"slider,min=4,max=16,default=8,sec=dot,label=圆点尺寸(px)"`

	DotColor string `json:"dotColor,omitempty" ct:"color,maxlen=100,sec=dot,label=圆点颜色" l10n:"-"`

	DotActiveColor string `json:"dotActiveColor,omitempty" ct:"color,maxlen=100,sec=dot,label=圆点选中颜色" l10n:"-"`

	DotGap int `json:"dotGap,omitempty" ct:"slider,min=2,max=24,default=8,sec=dot,label=圆点间距(px)"`

	// 圆点图标：空值保留 DotStyle 决定的圆点/短横线；非空每颗圆点渲染这个 svg，
	// 颜色走 currentColor（未选中 DotColor、选中 DotActiveColor）。
	DotIcon string `json:"dotIcon,omitempty" ct:"icon,sec=dot,label=圆点图标" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.ValidateSelf(node, ids); err != nil {
		return err
	}
	return core.ValidateChildren(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	if p.PerView.Desktop < 0 || p.PerView.Desktop > 6 || p.PerView.Tablet < 0 || p.PerView.Tablet > 6 || p.PerView.Mobile < 0 || p.PerView.Mobile > 6 {
		return fmt.Errorf("节点 %s: 每屏显示数需在 0~6 之间", node.ID)
	}
	if p.ArrowSize != 0 && (p.ArrowSize < 8 || p.ArrowSize > 80) {
		return fmt.Errorf("节点 %s: 箭头尺寸需在 8~80 之间", node.ID)
	}
	if err = core.RequireIconNames(node.ID, "arrowPrevIcon", p.ArrowPrevIcon, "arrowNextIcon", p.ArrowNextIcon, "dotIcon", p.DotIcon); err != nil {
		return err
	}
	switch p.ArrowStyle {
	case "", ArrowSolid, ArrowSquare, ArrowGhost, ArrowOutline:
	default:
		return fmt.Errorf("节点 %s: 箭头样式只支持 solid / square / ghost / outline", node.ID)
	}
	switch p.ArrowPosition {
	case "", ArrowInside, ArrowOutside, ArrowBottom:
	default:
		return fmt.Errorf("节点 %s: 箭头位置只支持 inside / outside / bottom", node.ID)
	}
	if p.ArrowRadius < 0 || p.ArrowRadius > 50 {
		return fmt.Errorf("节点 %s: 箭头圆角需在 0~50 之间", node.ID)
	}
	switch p.DotStyle {
	case "", DotShapeRound, DotShapeBar, DotShapeProgress:
	default:
		return fmt.Errorf("节点 %s: 圆点样式只支持 dot / bar / progress", node.ID)
	}
	switch p.DotPosition {
	case "", DotOutside, DotInside:
	default:
		return fmt.Errorf("节点 %s: 圆点位置只支持 inside / outside", node.ID)
	}
	if p.DotSize != 0 && (p.DotSize < 4 || p.DotSize > 16) {
		return fmt.Errorf("节点 %s: 圆点尺寸需在 4~16 之间", node.ID)
	}
	if p.DotGap != 0 && (p.DotGap < 2 || p.DotGap > 24) {
		return fmt.Errorf("节点 %s: 圆点间距需在 2~24 之间", node.ID)
	}
	for _, c := range []struct{ name, val string }{
		{"右侧露边宽度", p.Peek},
		{"箭头底色", p.ArrowBg},
		{"箭头颜色", p.ArrowColor},
		{"圆点容器底色", p.DotContainerBg},
		{"圆点容器圆角", p.DotContainerRadius},
		{"圆点容器内距", p.DotContainerPadding},
		{"圆点底部距离", p.DotOffset},
		{"圆点颜色", p.DotColor},
		{"圆点选中颜色", p.DotActiveColor},
	} {
		if c.val != "" && !core.IsSafeCSSValue(c.val) {
			return fmt.Errorf("节点 %s: %s 含不安全字符", node.ID, c.name)
		}
	}
	if p.DotContainerPadding != "" {
		parts := strings.Fields(p.DotContainerPadding)
		if len(parts) == 0 || len(parts) > 4 {
			return fmt.Errorf("节点 %s: 圆点容器内距需为 1~4 个非负长度", node.ID)
		}
		for _, part := range parts {
			if n, _, ok := core.ParseGeometryLength(part); !ok || n < 0 {
				return fmt.Errorf("节点 %s: 圆点容器内距需为 1~4 个非负长度", node.ID)
			}
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	if len(node.Children) == 0 {
		return fmt.Errorf("%w: 节点 %s: 轮播至少需要一个 slide（把组件拖入内部）", core.ErrIncompleteNode, node.ID)
	}
	return nil
}

//go:embed slider.css
var sliderCSS string

// pxOrEmpty 把 0 当「未设置」：尺寸类字段的零值不该产出 0px，而应让 CSS 兜底。
func pxOrEmpty(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n) + "px"
}

// percentOrEmpty 同理，圆角按百分比表达（50% 即正圆）。
// 0 视为「未设置」而不是直角 —— props 里「没填」与「填了 0」无法区分，
// 直角由 ArrowStyle=square 表达，不需要第二个入口。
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

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	perView := p.PerView.Desktop
	if perView <= 0 {
		perView = 1
	}
	if perView > 6 {
		perView = 6
	}
	maxPV := max(perView, max(p.PerView.Tablet, p.PerView.Mobile))
	gap := p.Gap
	if gap == "" {
		// 单张全幅轮播未显式设间距时贴边不留白；多图同屏保留默认 16px 间距。
		if maxPV <= 1 {
			gap = "0px"
		} else {
			gap = "16px"
		}
	}
	peek := p.Peek
	slideW := func(n int, allowPeek bool) string {
		if n <= 0 || n > 6 {
			return ""
		}
		if allowPeek && peek != "" {
			return fmt.Sprintf("calc((100%% - %s) / %d)", peek, n)
		}
		return strconv.FormatFloat(100.0/float64(n), 'f', 4, 64) + "%"
	}

	// 样式参数：零值/空串保持空，样式源里对应的自定义属性声明会被整条省略，
	// 于是消费端 var(--sky-slider-*, 默认值) 的第二个参数生效 —— 默认值只有一处来源。
	vars := map[string]string{
		"gap":          gap,
		"slideDesktop": slideW(perView, true),
		"slideTablet":  slideW(p.PerView.Tablet, true),
		"slideMobile":  slideW(p.PerView.Mobile, false),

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
		"arrowBottom":  core.BoolVar(arrowPositionOf(p.ArrowPosition) == ArrowBottom),

		"dotInside":           core.BoolVar(p.DotPosition == DotInside),
		"dotContainerBg":      p.DotContainerBg,
		"dotContainerRadius":  p.DotContainerRadius,
		"dotContainerPadding": p.DotContainerPadding,
		"dotOffset":           p.DotOffset,
		"hideArrowsMobile":    core.BoolVar(p.HideArrowsMobile),
		"mobileArrowOnly":     core.BoolVar(p.HideArrowsMobile && (!p.ShowDots || p.DotPosition == DotInside)),
		"dotSize":             pxOrEmpty(p.DotSize),
		"dotGap":              pxOrEmpty(p.DotGap),
		"dotColor":            p.DotColor,
		"dotActiveColor":      p.DotActiveColor,
		"dotBar":              core.BoolVar(dotStyleOf(p.DotStyle) == DotShapeBar),
		"dotProgress":         core.BoolVar(dotStyleOf(p.DotStyle) == DotShapeProgress),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, sliderCSS, vars); err != nil {
		core.ReportCSSCompileFailure("slider", err)
	}
}

//go:embed slider.html
var sliderTemplate string

//go:embed slider_pagination.html
var sliderPaginationTemplate string
