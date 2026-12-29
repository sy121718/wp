package productbrands

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productBrands"

const (
	ModeStatic     = "static"
	ModeCollection = "collection"

	LayoutGrid    = "grid"
	LayoutMarquee = "marquee"
)

type StaticBrand struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Name string `json:"name,omitempty" l10n:"-"`
	Slug string `json:"slug,omitempty" l10n:"-"`
	Logo string `json:"logo,omitempty" l10n:"-"`
}

type Props struct {
	DataMode  string        `json:"dataMode,omitempty" ct:"select,static=示例/静态,collection=读取真实商城品牌,default=static,sec=content,label=数据来源" l10n:"-"`
	Heading   string        `json:"heading,omitempty" ct:"string,maxlen=60,sec=content,label=区块标题" l10n:"plain"`
	Layout    string        `json:"layout,omitempty" ct:"select,grid=网格陈列,marquee=横向滚动带,default=grid,sec=content,label=排布形态" l10n:"-"`
	Columns   int           `json:"columns,omitempty" ct:"int,min=2,max=8,default=5,sec=content,label=桌面列数"`
	Limit     int           `json:"limit,omitempty" ct:"int,min=1,max=32,default=10,sec=content,label=数量上限"`
	Grayscale bool          `json:"grayscale,omitempty" ct:"bool,default=true,sec=content,label=默认灰度/悬停还原彩标"`
	Items     []StaticBrand `json:"items,omitempty"`

	LogoHeight  string             `json:"logoHeight,omitempty" ct:"dimension,maxlen=20,sec=style,label=Logo最大高度" l10n:"-"`
	CardBg      string             `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=悬停边框主色" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "items",
		Field:    "name",
		Noun:     "品牌",
		Label:    "品牌名称",
		AddText:  "+ 添加示例品牌",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "slug", Label: "链接标识(Slug)", Kind: "text"},
			{Key: "logo", Label: "品牌 Logo", Kind: "media"},
		},
	}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "品牌 Logo 墙",
		Hint:            "网格或滚动带展示合作品牌 Logo，支持灰度悬停还原与同步商城真实品牌库",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":  ModeStatic,
			"heading":   "合作品牌矩阵",
			"layout":    LayoutGrid,
			"columns":   5,
			"limit":     10,
			"grayscale": true,
			"items": []any{
				map[string]any{"name": "SONIC", "slug": "sonic", "logo": "/static/img/placeholder-card.svg"},
				map[string]any{"name": "AUREGON", "slug": "auregon", "logo": "/static/img/compare-before.svg"},
				map[string]any{"name": "VERTEX", "slug": "vertex", "logo": "/static/img/compare-after.svg"},
				map[string]any{"name": "LUMINA", "slug": "lumina", "logo": "/static/img/placeholder-card.svg"},
				map[string]any{"name": "KINETIC", "slug": "kinetic", "logo": "/static/img/compare-before.svg"},
			},
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCollection:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	switch effectiveLayout(p) {
	case LayoutGrid, LayoutMarquee:
	default:
		return fmt.Errorf("无效的排布形态 %q", p.Layout)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveLayout(p *Props) string {
	if p == nil || strings.TrimSpace(p.Layout) == "" {
		return LayoutGrid
	}
	return strings.TrimSpace(p.Layout)
}

func effectiveColumns(p *Props) int {
	if p == nil || p.Columns < 2 {
		return 5
	}
	if p.Columns > 8 {
		return 8
	}
	return p.Columns
}

func effectiveLimit(p *Props) int {
	if p == nil || p.Limit < 1 {
		return 10
	}
	if p.Limit > 32 {
		return 32
	}
	return p.Limit
}

//go:embed productbrands.css
var brandsCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	logoHeight := "40px"
	cardBg := "var(--sky-c-surface, #fff)"
	border := "var(--sky-c-border, #e5e7eb)"
	accent := "var(--sky-c-primary, #2563eb)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.LogoHeight); v != "" {
			logoHeight = v
		}
		if v := strings.TrimSpace(p.CardBg); v != "" {
			cardBg = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			border = v
		}
		if v := strings.TrimSpace(p.AccentColor); v != "" {
			accent = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"logoHeight":  logoHeight,
		"cardBg":      cardBg,
		"borderColor": border,
		"accentColor": accent,
		"radius":      radius,
		"cols":        fmt.Sprintf("%d", effectiveColumns(p)),
		"grayscale":   core.BoolVar(p != nil && p.Grayscale),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, brandsCSS, vars); err != nil {
		core.ReportCSSCompileFailure("productbrands", err)
	}
}

//go:embed product_brands.html
var brandsTemplate string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-pbrand-heading", "label": "sky-pbrand-name"})
	core.RegisterTemplate("product_brands", brandsTemplate)
}
