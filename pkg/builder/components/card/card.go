package card

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.card"

const (
	LayoutVertical          = "vertical"
	LayoutHorizontal        = "horizontal"
	LayoutHorizontalReverse = "horizontalReverse"
	LayoutOverlay           = "overlay"
)

var imageRatios = map[string]string{
	"auto": "",
	"16/9": "16 / 9",
	"4/3":  "4 / 3",
	"1/1":  "1 / 1",
	"3/4":  "3 / 4",
}

type Props struct {
	Layout string `json:"layout,omitempty" ct:"select,=自动,vertical=上图下文,horizontal=左图右文,horizontalReverse=右图左文,overlay=背景大图叠字,default=,sec=content,label=排布方向" l10n:"-"`

	BadgeText string `json:"badgeText,omitempty" ct:"text,maxlen=40,sec=content,label=顶部角标" l10n:"text"`

	Title string `json:"title,omitempty" ct:"text,maxlen=200,sec=content,label=标题" l10n:"text"`

	TitleTag string `json:"titleTag,omitempty" ct:"select,=默认（h3）,h2=二级标题,h3=三级标题,h4=四级标题,h5=五级标题,default=,sec=content,label=标题层级" l10n:"-"`

	Text string `json:"text,omitempty" ct:"richtext,maxlen=1000,sec=content,label=正文" l10n:"html"`

	ImageSrc string `json:"imageSrc,omitempty" ct:"media,maxlen=500,sec=content,label=图片" l10n:"-"`

	Label string `json:"label,omitempty" ct:"text,maxlen=50,sec=content,label=按钮文字" l10n:"text,maxRunes=50"`

	ButtonLink string `json:"buttonLink,omitempty" ct:"text,maxlen=500,sec=content,label=按钮链接" l10n:"-"`

	FilterCategory string `json:"filterCategory,omitempty" ct:"text,maxlen=120,sec=content,label=筛选分类标签,placeholder=如 新品,热卖（供筛选标签过滤）" l10n:"-"`

	Loading string `json:"loading,omitempty" ct:"select,=默认（继承主题）,on=开启懒加载,off=关闭懒加载,lazy=懒加载（旧）,eager=立即加载（旧）,default=,sec=content,label=图片加载" l10n:"-"`

	FetchPriority string `json:"fetchPriority,omitempty" ct:"select,=自动,high=高优先,low=低优先,default=,sec=content,label=加载优先级" l10n:"-"`

	ImageRatio string `json:"imageRatio,omitempty" ct:"select,auto=原图比例,16/9=16:9,4/3=4:3,1/1=1:1,3/4=3:4,default=auto,sec=style,label=图片宽高比" l10n:"-"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`

	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=30,sec=style,label=卡片圆角" l10n:"-"`

	Padding string `json:"padding,omitempty" ct:"margin,maxlen=40,sec=style,label=内边距" l10n:"-"`

	Shadow string `json:"shadow,omitempty" ct:"select,none=无,sm=小,md=中,lg=大,xl=特大,default=none,sec=style,label=阴影级别" l10n:"-"`

	HoverLift bool `json:"hoverLift,omitempty" ct:"bool,sec=style,label=悬停上浮"`

	TiltGlare bool `json:"tiltGlare,omitempty" ct:"bool,sec=style,label=3D 倾角光斑"`

	CornerPeel bool `json:"cornerPeel,omitempty" ct:"bool,sec=style,label=悬停折角卷边"`

	Palette string `json:"palette,omitempty" ct:"select,=跟随主题主色,primary=主色,secondary=辅色,accent=强调色,success=成功,warning=警告,danger=危险,neutral=中性,sec=style,label=语义色板" l10n:"-"`

	BadgeColor string `json:"badgeColor,omitempty" ct:"color,maxlen=200,sec=style,label=角标颜色" l10n:"-"`

	TitleColor string `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=正文颜色" l10n:"-"`

	ButtonColor string `json:"buttonColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮底色" l10n:"-"`

	ButtonTextColor string `json:"buttonTextColor,omitempty" ct:"color,maxlen=200,sec=style,label=按钮文字色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var cardLegacyKeys = []core.LegacyKey{
	{From: "buttonText", To: "label"},
}

func (p *Props) NormalizeLegacy(raw json.RawMessage) error {
	return core.ApplyLegacyKeysInto(raw, p, cardLegacyKeys)
}

func (p *Props) LegacyKeys() []core.LegacyKey { return cardLegacyKeys }

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "卡片",
		ContentKeys:     []string{"title", "text", "label"},
		Hint:            "多向图文卡片",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"title":      "卡片标题",
			"text":       "卡片正文内容。",
			"label":      "了解更多",
			"buttonLink": "/",
		},
		TypeName:      Type,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if err := core.ValidateColorPalette(p.Palette); err != nil {
		return err
	}
	if p.ButtonLink != "" && !core.IsSafeURL(p.ButtonLink) {
		return fmt.Errorf("按钮链接协议非法: %q", p.ButtonLink)
	}
	switch p.Layout {
	case "", LayoutVertical, LayoutHorizontal, LayoutHorizontalReverse, LayoutOverlay:
	default:
		return fmt.Errorf("排布方向非法: %q", p.Layout)
	}
	switch p.ImageRatio {
	case "", "auto", "16/9", "4/3", "1/1", "3/4":
	default:
		return fmt.Errorf("图片宽高比非法: %q", p.ImageRatio)
	}
	switch p.Shadow {
	case "", "none", "sm", "md", "lg", "xl":
	default:
		return fmt.Errorf("阴影级别非法: %q", p.Shadow)
	}
	for _, f := range []struct{ name, val string }{
		{"卡片圆角", p.Radius},
		{"内边距", p.Padding},
		{"边框颜色", p.BorderColor},
		{"角标颜色", p.BadgeColor},
	} {
		if f.val != "" && !core.IsSafeCSSValue(f.val) {
			return fmt.Errorf("%s含不安全字符: %q", f.name, f.val)
		}
	}
	return nil
}

//go:embed card.css
var cardCSS string

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	isOverlay := p.Layout == LayoutOverlay
	titleDefault := "var(--sky-c-text, #111827)"
	textDefault := "var(--sky-c-text-mute, #6b7280)"
	if isOverlay {
		titleDefault = "var(--sky-c-on-primary, #ffffff)"
		textDefault = "rgba(255, 255, 255, 0.88)"
	}
	shadowVal := ""
	if v, ok := core.ShadowPresets[p.Shadow]; ok {
		shadowVal = v
	}
	horizDir := "row"
	if p.Layout == LayoutHorizontalReverse {
		horizDir = "row-reverse"
	}
	isHoriz := p.Layout == LayoutHorizontal || p.Layout == LayoutHorizontalReverse
	accentDefault := "var(--sky-c-primary, #2563eb)"
	if p.Palette != "" {
		accentDefault = core.ResolvePaletteColor(p.Palette, "")
	}

	vars := map[string]string{
		"card_bg":      orDefault(p.CardBg, "var(--sky-c-surface, #fff)"),
		"border_color": orDefault(p.BorderColor, "var(--sky-c-border, #e5e7eb)"),
		"radius":       orDefault(p.Radius, "var(--sky-radius-xl, 12px)"),
		"padding":      orDefault(p.Padding, "var(--sky-density-pad, var(--sky-space-7, 16px))"),
		"shadow":       shadowVal,
		"img_ratio":    imageRatios[p.ImageRatio],
		"has_badge":    core.BoolVar(strings.TrimSpace(p.BadgeText) != ""),
		"badge_color":  orDefault(p.BadgeColor, accentDefault),
		"hover_lift":   core.BoolVar(p.HoverLift),
		"tilt_glare":   core.BoolVar(p.TiltGlare),
		"corner_peel":  core.BoolVar(p.CornerPeel),
		"layout_auto":  core.BoolVar(p.Layout == ""),
		"layout_horiz": core.BoolVar(isHoriz),
		"horiz_dir":    horizDir,
		"layout_over":  core.BoolVar(isOverlay),
		"title":        orDefault(p.TitleColor, titleDefault),
		"text":         orDefault(p.TextColor, textDefault),
		"btn_bg":       orDefault(p.ButtonColor, accentDefault),
		"btn_text":     orDefault(p.ButtonTextColor, "var(--sky-c-on-primary, #fff)"),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, cardCSS, vars); err != nil {
		core.ReportCSSCompileFailure("card", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"image": "sky-card-image", "badge": "sky-card-badge", "title": "sky-card-title", "text": "sky-card-text", "button": "sky-card-btn"})
	core.RegisterTemplate("card", cardTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initCardTilt"},
		Feats:         []string{"data-card-tilt"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

//go:embed card.html
var cardTemplate string

//go:embed assets/enhance.js
var enhanceJS string
