package catalogexplorer

import (
	_ "embed"
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.catalogExplorer"

const (
	ModeStatic     = "static"
	ModeCollection = "collection"

	PosSidebar = "sidebar"
	PosTop     = "top"
	PosDrawer  = "drawer"
)

type Props struct {
	DataMode        string `json:"dataMode,omitempty" ct:"select,static=示例/静态,collection=真实商品目录,default=static,sec=content,label=数据来源" l10n:"-"`
	Heading         string `json:"heading,omitempty" ct:"string,maxlen=60,sec=content,label=区块标题" l10n:"plain"`
	FilterPos       string `json:"filterPos,omitempty" ct:"select,sidebar=左侧常驻筛选栏,top=顶部横向筛选条,drawer=抽屉弹出筛选,default=sidebar,sec=content,label=筛选器位置" l10n:"-"`
	DefaultCols     string `json:"defaultCols,omitempty" ct:"select,2=2列网格,3=3列网格,4=4列网格,list=列表视图,default=3,sec=content,label=默认视图" l10n:"-"`
	Currency        string `json:"currency,omitempty" ct:"string,maxlen=8,sec=content,label=货币符号" l10n:"-"`
	ShowPriceFilter bool   `json:"showPriceFilter,omitempty" ct:"bool,default=true,sec=content,label=显示价格区间筛选"`
	ShowSearch      bool   `json:"showSearch,omitempty" ct:"bool,sec=content,label=显示商品关键词搜索"`
	ShowSaleOnly    bool   `json:"showSaleOnly,omitempty" ct:"bool,default=true,sec=content,label=显示特惠开关"`

	AccentColor string             `json:"accentColor,omitempty" ct:"color,maxlen=200,sec=style,label=激活高亮主色" l10n:"-"`
	CardBg      string             `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景色" l10n:"-"`
	BorderColor string             `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`
	Radius      string             `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`
	Advanced    core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "商城多维筛选目录",
		Hint:            "集成分类/品牌/价格/特惠筛选、已选条件清除条、排序与 2/3/4/列表视图切换",
		ValidateExtra:   validateExtra,
		DefaultProps: map[string]any{
			"dataMode":        ModeStatic,
			"heading":         "全部精选商品",
			"filterPos":       PosSidebar,
			"defaultCols":     "3",
			"currency":        "¥",
			"showPriceFilter": true,
			"showSaleOnly":    true,
		},
	},
}}

func validateExtra(p *Props, _ string) error {
	switch effectiveMode(p) {
	case ModeStatic, ModeCollection:
	default:
		return fmt.Errorf("无效的数据来源 %q", p.DataMode)
	}
	switch effectivePos(p) {
	case PosSidebar, PosTop, PosDrawer:
	default:
		return fmt.Errorf("无效的筛选器位置 %q", p.FilterPos)
	}
	switch effectiveCols(p) {
	case "2", "3", "4", "list":
	default:
		return fmt.Errorf("无效的默认视图 %q", p.DefaultCols)
	}
	return nil
}

func effectiveMode(p *Props) string {
	if p == nil || strings.TrimSpace(p.DataMode) == "" {
		return ModeStatic
	}
	return strings.TrimSpace(p.DataMode)
}

func effectivePos(p *Props) string {
	if p == nil || strings.TrimSpace(p.FilterPos) == "" {
		return PosSidebar
	}
	return strings.TrimSpace(p.FilterPos)
}

func effectiveCols(p *Props) string {
	if p == nil || strings.TrimSpace(p.DefaultCols) == "" {
		return "3"
	}
	return strings.TrimSpace(p.DefaultCols)
}

func effectiveCurrency(p *Props) string {
	if p == nil || strings.TrimSpace(p.Currency) == "" {
		return "¥"
	}
	return strings.TrimSpace(p.Currency)
}

//go:embed catalogexplorer.css
var ceCSS string

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	accent := "var(--sky-c-primary, #2563eb)"
	cardBg := "var(--sky-c-surface, #fff)"
	border := "var(--sky-c-border, #e5e7eb)"
	radius := "var(--sky-radius-xl, 12px)"
	if p != nil {
		if v := strings.TrimSpace(p.AccentColor); v != "" {
			accent = v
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
		"accentColor": accent,
		"cardBg":      cardBg,
		"borderColor": border,
		"radius":      radius,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, ceCSS, vars); err != nil {
		core.ReportCSSCompileFailure("catalogexplorer", err)
	}
}

//go:embed catalog_explorer.html
var ceTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"title": "sky-ce-title", "image": "sky-ce-media", "price": "sky-ce-prices"})
	core.RegisterTemplate("catalog_explorer", ceTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initCatalogExplorers"},
		Feats:  []string{"data-catalog-explorer"},
		Source: enhanceJS,
	})
}
