package productcard

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"math"
	"regexp"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.productCard"

const (
	defaultCurrency = "¥"

	defaultTitleTag = "h3"

	DataModeStatic     = "static"
	DataModeCollection = "collection"
)

// StaticProduct 是静态录入模式下的一张商品卡；字段与集合项同口径。
type StaticProduct struct {
	Title        string `json:"title,omitempty" ct:"string,maxlen=120,sec=content,label=商品标题,showif=dataMode:static" l10n:"-"`
	Image        string `json:"image,omitempty" ct:"media,maxlen=400,sec=content,label=主图,showif=dataMode:static" l10n:"-"`
	HoverImage   string `json:"hoverImage,omitempty" ct:"media,maxlen=400,sec=content,label=悬停第二张附图,showif=dataMode:static" l10n:"-"`
	ImageAlt     string `json:"imageAlt,omitempty" ct:"text,maxlen=80,sec=content,label=主图说明,showif=dataMode:static" l10n:"-"`
	Brand        string `json:"brand,omitempty" ct:"text,maxlen=60,sec=content,label=品牌名,showif=dataMode:static" l10n:"-"`
	Price        string `json:"price,omitempty" ct:"text,maxlen=40,sec=content,label=价格,showif=dataMode:static" l10n:"-"`
	ComparePrice string `json:"comparePrice,omitempty" ct:"text,maxlen=40,sec=content,label=划线价,showif=dataMode:static" l10n:"-"`
	Tags         string `json:"tags,omitempty" ct:"text,maxlen=120,sec=content,label=标签（逗号分隔）,showif=dataMode:static" l10n:"-"`
	Link         string `json:"link,omitempty" ct:"text,maxlen=200,sec=content,label=链接,showif=dataMode:static" l10n:"-"`
}

var fieldPathRe = regexp.MustCompile(`^(item|product)\.[a-z][a-zA-Z0-9_]*$`)

type Props struct {
	// DataMode=static 时不读内容解析器，普通页面也能插入商品卡。
	DataMode string `json:"dataMode,omitempty" ct:"select,static=静态录入,collection=数据源绑定,default=collection,sec=content,label=取数模式" l10n:"-"`

	// StaticItem 是静态录入的唯一一张卡（商品卡是单卡组件）。
	StaticItem StaticProduct `json:"staticItem,omitempty" ct:"group"`

	ImageField string `json:"imageField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=主图字段,showif=dataMode:collection" l10n:"-"`

	ImageAltField string `json:"imageAltField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=主图 alt 字段,showif=dataMode:collection" l10n:"-"`

	TitleField string `json:"titleField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=标题字段,showif=dataMode:collection" l10n:"-"`

	PriceField string `json:"priceField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=价格字段,showif=dataMode:collection" l10n:"-"`

	ComparePriceField string `json:"comparePriceField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=划线价字段,showif=dataMode:collection" l10n:"-"`

	TagsField string `json:"tagsField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=标签字段,showif=dataMode:collection" l10n:"-"`

	LinkField string `json:"linkField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=链接字段,showif=dataMode:collection" l10n:"-"`

	LinkPrefix string `json:"linkPrefix,omitempty" ct:"text,maxlen=200,sec=content,label=链接前缀" l10n:"-"`

	Currency string `json:"currency,omitempty" ct:"string,maxlen=8,sec=content,label=货币符号" l10n:"-"`

	TitleTag string `json:"titleTag,omitempty" ct:"select,h2=二级标题,h3=三级标题,h4=四级标题,default=h3,sec=content,label=标题层级" l10n:"-"`

	ShowDiscountBadge bool `json:"showDiscountBadge,omitempty" ct:"bool,default=true,sec=content,label=显示折扣角标(-XX%)"`

	HoverSecondImage bool `json:"hoverSecondImage,omitempty" ct:"bool,default=true,sec=content,label=悬停切换第二张附图"`

	ActionText string `json:"actionText,omitempty" ct:"text,maxlen=24,sec=content,label=操作按钮文案(留空不显示)" l10n:"-"`

	CardLayout string `json:"cardLayout,omitempty" ct:"select,=竖排标准卡,horizontal=横排主推卡(左图右文),sec=style,label=卡片版式" l10n:"-"`

	ImageRatio string `json:"imageRatio,omitempty" ct:"select,=4:3(默认),1/1=1:1方形,3/4=3:4服饰竖图,16/9=16:9宽屏,sec=style,label=主图宽高比" l10n:"-"`

	TitleLines int `json:"titleLines,omitempty" ct:"int,min=0,max=4,sec=style,label=标题最多行数(0不限)"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`

	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=边框颜色" l10n:"-"`

	CardRadius string `json:"cardRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`

	PriceColor string `json:"priceColor,omitempty" ct:"color,maxlen=200,sec=style,label=现价颜色" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		ValidateExtra:   validateExtra,
		PaletteCategory: core.PaletteCategoryBasic,
		// 默认仍走实体绑定（保持调色板 RequiredEntityTypes 与既有插入规则）；
		// 手工把 dataMode 切到 static 后，普通页面也能插入而不依赖内容解析器。
		PaletteEntityContext: true,
		ContentKeys:          []string{"dataMode", "staticItem"},
		DisplayName:          "商品卡",
		Hint:                 "吃商品数据或静态录入的最小展示单元",
		DefaultProps: map[string]any{
			"dataMode":          DataModeCollection,
			"staticItem":        StaticProduct{},
			"imageField":        "item.images",
			"titleField":        "item.name",
			"priceField":        "item.priceRange",
			"comparePriceField": "item.comparePrice",
			"tagsField":         "item.tags",
			"linkField":         "item.url",
			"linkPrefix":        "",
			"currency":          "¥",
			"titleTag":          "h3",
		},
	},
}}

type slotField struct {
	Slot  string
	Field string
}

const (
	slotImage        = "image"
	slotImageAlt     = "imageAlt"
	slotTitle        = "title"
	slotPrice        = "price"
	slotComparePrice = "comparePrice"
	slotTags         = "tags"
	slotLink         = "link"
)

func (p *Props) slotFields() []slotField {
	if p == nil {
		return nil
	}
	return []slotField{
		{Slot: slotImage, Field: strings.TrimSpace(p.ImageField)},
		{Slot: slotImageAlt, Field: strings.TrimSpace(p.ImageAltField)},
		{Slot: slotTitle, Field: strings.TrimSpace(p.TitleField)},
		{Slot: slotPrice, Field: strings.TrimSpace(p.PriceField)},
		{Slot: slotComparePrice, Field: strings.TrimSpace(p.ComparePriceField)},
		{Slot: slotTags, Field: strings.TrimSpace(p.TagsField)},
		{Slot: slotLink, Field: strings.TrimSpace(p.LinkField)},
	}
}

func effectiveDataMode(p *Props) string {
	if p != nil && strings.TrimSpace(p.DataMode) == DataModeStatic {
		return DataModeStatic
	}
	return DataModeCollection
}

func validateExtra(p *Props, _ string) (err error) {
	if effectiveDataMode(p) == DataModeStatic {
		return nil
	}
	declared := 0
	for _, s := range p.slotFields() {
		if s.Field == "" {
			continue
		}
		declared++
		if !fieldPathRe.MatchString(s.Field) {
			return fmt.Errorf("无效的字段路径 %q（期望 item.字段名 或 product.字段名，如 item.name）", s.Field)
		}
	}
	if declared == 0 {
		return fmt.Errorf("至少需要声明一个商品字段（主图 / 标题 / 价格 / 划线价 / 标签 / 链接）")
	}
	switch p.TitleTag {
	case "", "h2", "h3", "h4":
	default:
		return fmt.Errorf("无效的标题层级 %q", p.TitleTag)
	}
	if p.CardRadius != "" && !core.IsSafeCSSValue(p.CardRadius) {
		return fmt.Errorf("无效的卡片圆角: %q", p.CardRadius)
	}
	return nil
}

func (c *Component) FieldBindings(node *core.Node) (refs []core.FieldRef, err error) {
	if node == nil {
		return nil, nil
	}
	var p Props
	if len(node.Props) > 0 {
		if uerr := json.Unmarshal(node.Props, &p); uerr != nil {
			return nil, fmt.Errorf("props 反序列化失败: %w", uerr)
		}
	}
	if effectiveDataMode(&p) == DataModeStatic {
		return nil, nil
	}
	for _, s := range p.slotFields() {
		if s.Field == "" {
			continue
		}
		prefix, field, ok := strings.Cut(s.Field, ".")
		if !ok || field == "" {
			return nil, fmt.Errorf("无效的字段路径 %q", s.Field)
		}

		if prefix != "item" && prefix != "product" {
			return nil, fmt.Errorf("无效的字段前缀 %q（只接受 item. 或 product.）", s.Field)
		}
		refs = append(refs, core.FieldRef{EntityType: "product", Field: field})
	}
	return refs, nil
}

func FormatPrice(currency, raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	amount, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return currency + value
	}
	if currency == "" {
		return strconv.FormatFloat(amount, 'f', 2, 64)
	}
	return currency + " " + strconv.FormatFloat(amount, 'f', 2, 64)
}

func DiscountPercent(priceRaw, compareRaw string) int {
	price, perr := strconv.ParseFloat(strings.TrimSpace(priceRaw), 64)
	compare, cerr := strconv.ParseFloat(strings.TrimSpace(compareRaw), 64)
	if perr != nil || cerr != nil || price <= 0 || compare <= price {
		return 0
	}
	percent := int(math.Floor((compare - price) / compare * 100))
	if percent <= 0 {
		return 0
	}
	return percent
}

func effectiveCurrency(p *Props) string {
	if p == nil || strings.TrimSpace(p.Currency) == "" {
		return defaultCurrency
	}
	return p.Currency
}

func effectiveTitleTag(p *Props) string {
	switch p.TitleTag {
	case "h2", "h3", "h4":
		return p.TitleTag
	default:
		return defaultTitleTag
	}
}

//go:embed productcard.css
var productCardCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	if p == nil {
		p = &Props{}
	}
	ratio := ""
	switch p.ImageRatio {
	case "1/1":
		ratio = "1 / 1"
	case "3/4":
		ratio = "3 / 4"
	case "16/9":
		ratio = "16 / 9"
	}
	lines := ""
	if p.TitleLines > 0 && p.TitleLines <= 4 {
		lines = strconv.Itoa(p.TitleLines)
	}
	vars := map[string]string{
		"horizontal":   core.BoolVar(p.CardLayout == "horizontal"),
		"img_ratio":    ratio,
		"title_lines":  lines,
		"card_bg":      strings.TrimSpace(p.CardBg),
		"border_color": strings.TrimSpace(p.BorderColor),
		"card_radius":  strings.TrimSpace(p.CardRadius),
		"price_color":  strings.TrimSpace(p.PriceColor),
		"has_extra":    core.BoolVar(p.ShowDiscountBadge || p.HoverSecondImage || strings.TrimSpace(p.ActionText) != "" || strings.TrimSpace(p.StaticItem.Brand) != ""),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, productCardCSS, vars); err != nil {
		panic(fmt.Sprintf("productCard 组件样式解析失败: %v", err))
	}
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("product_card", productcardTemplate)
}

//go:embed product_card.jet
var productcardTemplate string
