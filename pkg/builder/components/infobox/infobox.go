package infobox

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

const Type = "core.infobox"

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"icon": "sky-infobox-icon", "subtitle": "sky-infobox-subtitle", "text": "sky-infobox-text"})
	core.RegisterTemplate("infobox", infoboxTemplate)
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"icon":  "shield",
			"title": "信息框标题",
			"text":  "一句话描述你的服务或卖点。",
			"align": "center",
		},
		DisplayName: "信息框",
		ContentKeys: []string{"title", "text"},
		Hint:        "图标+标题+文本",
	}
}

type Props struct {
	Icon string `json:"icon,omitempty" ct:"icon,sec=content,label=图标" l10n:"-"`

	MediaImage string `json:"mediaImage,omitempty" ct:"media,sec=content,label=图片" l10n:"-"`

	MediaAlt string `json:"mediaAlt,omitempty" ct:"text,maxlen=200,sec=content,label=图片替代文本" l10n:"text"`

	Loading string `json:"loading,omitempty" ct:"select,=默认（继承主题）,on=开启懒加载,off=关闭懒加载,lazy=懒加载（旧）,eager=立即加载（旧）,default=,sec=content,label=图片加载" l10n:"-"`

	FetchPriority string `json:"fetchPriority,omitempty" ct:"select,=自动,high=高优先,low=低优先,default=,sec=content,label=加载优先级" l10n:"-"`

	Title string `json:"title,omitempty" ct:"text,maxlen=200,sec=content,label=标题" l10n:"text"`

	Text string `json:"text,omitempty" ct:"richtext,maxlen=2000,sec=content,label=描述" l10n:"html"`

	Link string `json:"link,omitempty" ct:"url,sec=content,label=链接" l10n:"-"`

	Palette string `json:"palette,omitempty" ct:"select,=跟随主题主色,primary=主色,secondary=辅色,accent=强调色,success=成功,warning=警告,danger=危险,neutral=中性,sec=style,label=语义色板" l10n:"-"`

	IconColor string `json:"iconColor,omitempty" ct:"color,maxlen=200,sec=style,label=图标颜色" l10n:"-"`

	TitleColor string `json:"titleColor,omitempty" ct:"color,maxlen=200,sec=style,label=标题颜色" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文本颜色" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=center,sec=style,label=对齐" l10n:"-"`

	IconPosition string `json:"iconPosition,omitempty" ct:"select,=顶部(随对齐),left=左侧横排,right=右侧横排,sec=style,label=图标/图片位置" l10n:"-"`

	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=卡片边框色" l10n:"-"`

	IconSize string `json:"iconSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=图标尺寸" l10n:"-"`

	Padding string `json:"padding,omitempty" ct:"margin,maxlen=30,sec=style,label=内边距" l10n:"-"`

	Background string `json:"background,omitempty" ct:"color,maxlen=200,sec=style,label=背景色" l10n:"-"`

	HoverBg string `json:"hoverBg,omitempty" ct:"color,maxlen=200,sec=style,label=悬停背景色" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=30,sec=style,label=圆角" l10n:"-"`

	Subtitle string `json:"subtitle,omitempty" ct:"text,maxlen=200,sec=content,label=副标题" l10n:"text"`

	SubtitleColor string `json:"subtitleColor,omitempty" ct:"color,maxlen=200,sec=style,label=副标题颜色" l10n:"-"`

	IconBgColor string `json:"iconBgColor,omitempty" ct:"color,maxlen=200,sec=style,label=图标背景色" l10n:"-"`

	IconBorderColor string `json:"iconBorderColor,omitempty" ct:"color,maxlen=200,sec=style,label=图标边框色" l10n:"-"`

	TitleTag string `json:"titleTag,omitempty" ct:"select,h2=H2,h3=H3,h4=H4,div=区块,default=h3,sec=style,label=标题标签" l10n:"-"`

	Label string `json:"label,omitempty" ct:"text,maxlen=100,sec=content,label=按钮文字" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var infoboxLegacyKeys = []core.LegacyKey{
	{From: "btnText", To: "label"},
}

func (p *Props) NormalizeLegacy(raw json.RawMessage) error {
	return core.ApplyLegacyKeysInto(raw, p, infoboxLegacyKeys)
}

func (p *Props) LegacyKeys() []core.LegacyKey { return infoboxLegacyKeys }

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 信息框为原子组件，不允许子节点", node.ID)
	}

	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	if p.Icon != "" {
		if _, ok := core.IconSVG(p.Icon); !ok {
			return fmt.Errorf("节点 %s: 未知图标 %q", node.ID, p.Icon)
		}
	}
	if err := core.ValidateColorPalette(p.Palette); err != nil {
		return fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	switch p.Align {
	case "", "left", "center", "right":
	default:
		return fmt.Errorf("节点 %s: 无效的对齐 %q", node.ID, p.Align)
	}
	if v := BuildView(&p, nil); v.WholeLink && v.LinkName == "" {
		return fmt.Errorf("节点 %s: 整卡链接需要标题、副标题、媒体替代文本或正文", node.ID)
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	return nil
}

//go:embed infobox.css
var infoboxCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	align := p.Align
	if align == "" {
		align = "center"
	}
	alignItems, textAlign := "center", "center"
	switch align {
	case "left":
		alignItems, textAlign = "flex-start", "left"
	case "right":
		alignItems, textAlign = "flex-end", "right"
	}
	iconSize := p.IconSize
	if iconSize == "" {
		iconSize = "40px"
	}

	iconColor := p.IconColor
	if iconColor == "" && p.Palette != "" {
		iconColor = core.ResolvePaletteColor(p.Palette, "")
	}

	vars := map[string]string{
		"alignItems":      alignItems,
		"textAlign":       textAlign,
		"padding":         p.Padding,
		"background":      p.Background,
		"borderColor":     p.BorderColor,
		"iconLeft":        core.BoolVar(p.IconPosition == "left"),
		"iconRight":       core.BoolVar(p.IconPosition == "right"),
		"iconSize":        iconSize,
		"iconColor":       iconColor,
		"titleColor":      p.TitleColor,
		"textColor":       p.TextColor,
		"subtitleColor":   p.SubtitleColor,
		"radius":          p.Radius,
		"hoverBg":         p.HoverBg,
		"iconBgColor":     p.IconBgColor,
		"iconBorderColor": p.IconBorderColor,
		"hasSubtitle":     core.BoolVar(p.Subtitle != ""),
		"label":           core.BoolVar(p.Label != ""),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, infoboxCSS, vars); err != nil {
		core.ReportCSSCompileFailure("infobox", err)
	}
}

//go:embed infobox.html
var infoboxTemplate string
