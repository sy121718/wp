package badge

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.badge"

const (
	VariantSolid   = "solid"
	VariantOutline = "outline"
	VariantSoft    = "soft"
)

const defaultColor = "var(--sky-c-primary, #2563eb)"

type Props struct {
	Text string `json:"text,omitempty" ct:"text,maxlen=50,sec=content,label=文字" l10n:"text"`

	Count int `json:"count,omitempty" ct:"int,min=0,max=99999,sec=content,label=数字计数(大于0时显示数字角标)"`

	MaxCount int `json:"maxCount,omitempty" ct:"int,min=1,max=9999,default=99,sec=content,label=数字封顶(超显示N+),showif=count:*"`

	Dot bool `json:"dot,omitempty" ct:"bool,sec=content,label=前置状态圆点"`

	Icon string `json:"icon,omitempty" ct:"icon,sec=content,label=前置小图标" l10n:"-"`

	Link string `json:"link,omitempty" ct:"url,sec=content,label=跳转链接" l10n:"-"`

	Variant string `json:"variant,omitempty" ct:"select,solid=实心,outline=描边,soft=浅底,default=solid,sec=style,label=风格" l10n:"-"`

	Palette string `json:"palette,omitempty" ct:"select,=跟随主题主色,primary=主色,secondary=辅色,accent=强调色,success=成功,warning=警告,danger=危险,neutral=中性,sec=style,label=语义色板" l10n:"-"`

	Color string `json:"color,omitempty" ct:"color,maxlen=200,sec=style,label=主色调" l10n:"-"`

	TextColor string `json:"textColor,omitempty" ct:"color,maxlen=200,sec=style,label=文字颜色覆盖" l10n:"-"`

	FontSize string `json:"fontSize,omitempty" ct:"dimension,maxlen=20,sec=style,label=字号" l10n:"-"`

	Padding string `json:"padding,omitempty" ct:"margin,maxlen=30,sec=style,label=内边距" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=圆角" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "徽章 / 角标",
		Hint:            "文本胶囊、状态圆点或数字计数角标",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"text":    "新品",
			"variant": "solid",
		},
		TypeName:      Type,
		Cacheable:     true,
		ValidateExtra: validateExtra,
	},
}

func validateExtra(p *Props, nodeID string) (err error) {
	if p.Text == "" && p.Count <= 0 && !p.Dot {
		return fmt.Errorf("徽章必须提供文字、数字计数或圆点")
	}
	if err := core.ValidateColorPalette(p.Palette); err != nil {
		return err
	}
	if p.Icon != "" {
		if _, ok := core.IconSVG(p.Icon); !ok {
			return fmt.Errorf("未知图标 %q", p.Icon)
		}
	}
	if u := strings.TrimSpace(p.Link); u != "" && !core.IsSafeURL(u) {
		return fmt.Errorf("链接非法: %q", p.Link)
	}
	return nil
}

func effectiveColor(p *Props) string {
	return core.ResolvePaletteColor(p.Palette, p.Color)
}

//go:embed badge.css
var badgeCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	variant := p.Variant
	switch variant {
	case VariantOutline, VariantSoft:
	default:
		variant = VariantSolid
	}
	vars := map[string]string{
		"solid":     "",
		"outline":   "",
		"soft":      "",
		"color":     effectiveColor(p),
		"textColor": p.TextColor,
		"fontSize":  p.FontSize,
		"padding":   p.Padding,
		"radius":    p.Radius,
		"hasDecor":  core.BoolVar(p.Dot || p.Icon != "" || strings.TrimSpace(p.Link) != ""),
	}
	vars[variant] = "1"
	if err := core.ApplyComponentCSSTmpl(b, sel, badgeCSS, vars); err != nil {

		panic(fmt.Sprintf("badge 组件样式解析失败: %v", err))
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("badge", badgeTemplate)
}

//go:embed badge.jet
var badgeTemplate string
