package productcategories

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productCategories"

const (
	ModeStatic     = "static"
	ModeCollection = "collection"

	StyleGrid       = "grid"
	StyleCircle     = "circle"
	StylePills      = "pills"
	StyleMaskSubcat = "mask-subcat"
)

type StaticCategory struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Name        string `json:"name,omitempty" l10n:"-"`
	Slug        string `json:"slug,omitempty" l10n:"-"`
	Image       string `json:"image,omitempty" l10n:"-"`
	Description string `json:"description,omitempty" l10n:"-"`
	Count       int    `json:"count,omitempty"`
	Subcats     string `json:"subcats,omitempty" l10n:"-"`
}

type Props struct {
	DataMode  string           `json:"dataMode,omitempty" ct:"select,static=示例/静态,collection=读取真实商品分类,default=static,sec=content,label=数据来源" l10n:"-"`
	Heading   string           `json:"heading,omitempty" ct:"string,maxlen=60,sec=content,label=区块标题" l10n:"plain"`
	Style     string           `json:"style,omitempty" ct:"select,grid=卡片网格,circle=圆形图标,pills=轻量胶囊,mask-subcat=悬停遮罩二级分类,default=grid,sec=content,label=展示形态" l10n:"-"`
	Columns   int              `json:"columns,omitempty" ct:"int,min=2,max=6,default=4,sec=content,label=每行列数"`
	Limit     int              `json:"limit,omitempty" ct:"int,min=1,max=24,default=8,sec=content,label=数量上限"`
	ShowDesc  bool             `json:"showDesc,omitempty" ct:"bool,default=true,sec=content,label=显示分类简介"`
	ShowCount bool             `json:"showCount,omitempty" ct:"bool,default=true,sec=content,label=显示商品数量角标"`
	Items     []StaticCategory `json:"items,omitempty"`

	CardBg      string             `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=高亮主色" l10n:"-"`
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
		Noun:     "商品分类",
		Label:    "分类名称",
		AddText:  "+ 添加示例分类",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "slug", Label: "链接标识(Slug)", Kind: "text"},
			{Key: "image", Label: "封面图", Kind: "media"},
			{Key: "description", Label: "简介", Kind: "text"},
			{Key: "count", Label: "商品数", Kind: "number"},
			{Key: "subcats", Label: "子分类(名称:slug 逗号分隔)", Kind: "text"},
		},
	}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "商品分类橱窗",
		Hint:            "网格/圆图/胶囊/悬停子分类遮罩展示商品类目与数量角标",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":  ModeStatic,
			"heading":   "按品类选购",
			"style":     StyleGrid,
			"columns":   4,
			"limit":     8,
			"showDesc":  true,
			"showCount": true,
			"items": []any{
				map[string]any{"name": "无线耳机", "slug": "headphones", "image": "/static/img/placeholder-card.svg", "description": "高解析主动降噪", "count": 18, "subcats": "头戴降噪:anc,真无线:tws"},
				map[string]any{"name": "桌面音箱", "slug": "speakers", "image": "/static/img/compare-before.svg", "description": "工作室参考级声场", "count": 12, "subcats": "有源监听:monitor,低音炮:subwoofer"},
				map[string]any{"name": "便携解码", "slug": "dacs", "image": "/static/img/compare-after.svg", "description": "掌心随身高推力", "count": 9},
				map[string]any{"name": "声学配件", "slug": "accessories", "image": "/static/img/placeholder-card.svg", "description": "平衡线材与收纳", "count": 24},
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
	switch effectiveStyle(p) {
	case StyleGrid, StyleCircle, StylePills, StyleMaskSubcat:
	default:
		return fmt.Errorf("无效的展示形态 %q", p.Style)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveStyle(p *Props) string {
	if p == nil || strings.TrimSpace(p.Style) == "" {
		return StyleGrid
	}
	return strings.TrimSpace(p.Style)
}

func effectiveColumns(p *Props) int {
	if p == nil || p.Columns < 2 {
		return 4
	}
	if p.Columns > 6 {
		return 6
	}
	return p.Columns
}

func effectiveLimit(p *Props) int {
	if p == nil || p.Limit < 1 {
		return 8
	}
	if p.Limit > 24 {
		return 24
	}
	return p.Limit
}

//go:embed productcategories.css
var catCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	cardBg := "var(--sky-c-surface, #fff)"
	border := "var(--sky-c-border, #e5e7eb)"
	accent := "var(--sky-c-primary, #2563eb)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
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
		"cardBg":      cardBg,
		"borderColor": border,
		"accentColor": accent,
		"radius":      radius,
		"cols":        fmt.Sprintf("%d", effectiveColumns(p)),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, catCSS, vars); err != nil {
		core.ReportCSSCompileFailure("productcategories", err)
	}
}

//go:embed product_categories.html
var catTemplate string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-pcat-heading", "label": "sky-pcat-name"})
	core.RegisterTemplate("product_categories", catTemplate)
}
