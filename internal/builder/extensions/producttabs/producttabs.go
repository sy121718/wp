package producttabs

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productTabs"

const (
	ModeStatic     = "static"
	ModeCollection = "collection"
)

type TabGroup struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Title      string `json:"title,omitempty" l10n:"-"`
	CategoryID string `json:"categoryId,omitempty" l10n:"-"`
	Order      string `json:"order,omitempty" l10n:"-"`
	Limit      int    `json:"limit,omitempty"`
}

type Props struct {
	DataMode string     `json:"dataMode,omitempty" ct:"select,static=示例/静态,collection=真实商品集合,default=static,sec=content,label=数据来源" l10n:"-"`
	Heading  string     `json:"heading,omitempty" ct:"string,maxlen=60,sec=content,label=区块标题" l10n:"plain"`
	Currency string     `json:"currency,omitempty" ct:"string,maxlen=8,sec=content,label=货币符号" l10n:"-"`
	Columns  int        `json:"columns,omitempty" ct:"int,min=1,max=6,default=4,sec=content,label=每行列数"`
	PerTab   int        `json:"perTab,omitempty" ct:"int,min=1,max=24,default=4,sec=content,label=单页签数量上限"`
	Tabs     []TabGroup `json:"tabs,omitempty"`

	ActiveColor string             `json:"activeColor,omitempty" ct:"color,maxlen=200,sec=style,label=激活主色" l10n:"-"`
	CardBg      string             `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "tabs",
		Field:    "title",
		Noun:     "商品页签",
		Label:    "页签名称",
		AddText:  "+ 添加商品页签",
		Plain:    true,
		Extra: []core.RepeaterExtra{
			{Key: "categoryId", Label: "分类ID/Slug(留空全店)", Kind: "text"},
			{
				Key:   "order",
				Label: "排序方式",
				Kind:  "select",
				Options: []core.RepeaterOption{
					{Value: "newest", Label: "最新上架"},
					{Value: "price_asc", Label: "价格从低到高"},
					{Value: "price_desc", Label: "价格从高到低"},
				},
			},
			{Key: "limit", Label: "展示条数", Kind: "number"},
		},
	}
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "多页签商品陈列",
		Hint:            "按热销、新品或分类分组切换展示商品网格",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode": ModeStatic,
			"heading":  "精选好物分类推荐",
			"currency": "¥",
			"columns":  4,
			"perTab":   4,
			"tabs": []any{
				map[string]any{"title": "热销推荐", "order": "newest", "limit": 4},
				map[string]any{"title": "新品速递", "order": "newest", "limit": 4},
				map[string]any{"title": "超值精选", "order": "price_asc", "limit": 4},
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
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectiveColumns(p *Props) int {
	if p == nil || p.Columns < 1 {
		return 4
	}
	if p.Columns > 6 {
		return 6
	}
	return p.Columns
}

func effectivePerTab(p *Props) int {
	if p == nil || p.PerTab < 1 {
		return 4
	}
	if p.PerTab > 24 {
		return 24
	}
	return p.PerTab
}

func effectiveCurrency(p *Props) string {
	if p == nil || strings.TrimSpace(p.Currency) == "" {
		return "¥"
	}
	return strings.TrimSpace(p.Currency)
}

//go:embed producttabs.css
var tabsCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	active := "var(--sky-c-primary, #2563eb)"
	cardBg := "var(--sky-c-surface, #fff)"
	border := "var(--sky-c-border, #e5e7eb)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.ActiveColor); v != "" {
			active = v
		}
		if v := strings.TrimSpace(p.CardBg); v != "" {
			cardBg = v
		}
		if v := strings.TrimSpace(p.BorderColor); v != "" {
			border = v
		}
		if v := strings.TrimSpace(p.Radius); v != "" {
			radius = v
		}
	}
	vars := map[string]string{
		"activeColor": active,
		"cardBg":      cardBg,
		"borderColor": border,
		"radius":      radius,
		"cols":        fmt.Sprintf("%d", effectiveColumns(p)),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, tabsCSS, vars); err != nil {
		core.ReportCSSCompileFailure("producttabs", err)
	}
}

//go:embed product_tabs.html
var tabsTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-ptabs-title", "image": "sky-ptabs-media", "price": "sky-ptabs-prices"})
	core.RegisterTemplate("product_tabs", tabsTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initProductTabs"},
		Feats:         []string{"data-product-tabs-showcase"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}
