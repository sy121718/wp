package productlist

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"go_wp/pkg/builder/core"
)

const Type = "core.productList"

const collectionSourceProduct = "content:product"

const (
	filterKeyStatus       = "status"
	filterKeyCategoryID   = "categoryId"
	filterKeyCategoryIDs  = "categoryIds"
	filterKeyCategoryMode = "categoryMode"
	filterKeyBrandID      = "brandId"
	filterKeyBrandIDs     = "brandIds"
	filterKeyBrandMode    = "brandMode"
	filterKeyTagID        = "tagId"
	filterKeyTagIDs       = "tagIds"
	filterKeyTagMode      = "tagMode"
	filterKeyOnSale       = "onSale"
	filterKeyMinRating    = "minRating"
	filterKeyMinPrice     = "minPrice"
	filterKeyMaxPrice     = "maxPrice"
	filterKeyRelatedTo    = "relatedTo"

	optionFilterPrefix = "option."
)

var filterBlockNames = map[string]bool{
	"categories": true, "brands": true, "tags": true, "attributes": true,
}

var toolbarItemNames = map[string]bool{"search": true, "sort": true, "pageSize": true, "columns": true, "onSale": true}

type PriceRange struct {
	Min float64
	Max *float64
}

func ParsePriceRange(raw string) (out PriceRange, label string, err error) {
	token := strings.TrimSpace(raw)
	if token == "" {
		return out, "", fmt.Errorf("价格档位为空")
	}
	if strings.HasSuffix(token, "+") {
		min, perr := strconv.ParseFloat(strings.TrimSuffix(token, "+"), 64)
		if perr != nil || min < 0 {
			return out, "", fmt.Errorf("价格档位 %q 形状非法（正数+ 表示该值以上）", raw)
		}
		return PriceRange{Min: min}, raw, nil
	}
	low, high, ok := strings.Cut(token, "-")
	if !ok {
		return out, "", fmt.Errorf("价格档位 %q 形状非法（期望 下限-上限 或 下限+）", raw)
	}
	min, merr := strconv.ParseFloat(strings.TrimSpace(low), 64)
	max, xerr := strconv.ParseFloat(strings.TrimSpace(high), 64)
	if merr != nil || xerr != nil || min < 0 || max < 0 || min > max {
		return out, "", fmt.Errorf("价格档位 %q 形状非法（下限与上限必须是非负数且下限不大于上限）", raw)
	}
	return PriceRange{Min: min, Max: &max}, token, nil
}

func EffectivePriceBounds(p *Props) (min, max float64, err error) {
	min, max = 0, 1000
	if p == nil || strings.TrimSpace(p.PriceBounds) == "" {
		return min, max, nil
	}
	low, high, ok := strings.Cut(p.PriceBounds, ",")
	if !ok {
		return 0, 0, fmt.Errorf("滑块边界 %q 形状非法（期望 最小值,最大值）", p.PriceBounds)
	}
	parsedMin, merr := strconv.ParseFloat(strings.TrimSpace(low), 64)
	parsedMax, xerr := strconv.ParseFloat(strings.TrimSpace(high), 64)
	if merr != nil || xerr != nil || parsedMin < 0 || parsedMax <= parsedMin {
		return 0, 0, fmt.Errorf("滑块边界 %q 非法（最小值需为非负且小于最大值）", p.PriceBounds)
	}
	return parsedMin, parsedMax, nil
}

func PriceSliderEnabled(p *Props) bool {
	return p == nil || p.PriceSlider != "off"
}

func splitList(raw string) []string {
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		v := strings.TrimSpace(part)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

var optionKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const (
	LayoutGrid     = "grid"
	LayoutList     = "list"
	LayoutCarousel = "carousel"

	LayoutPagedGrid = "pagedGrid"

	OrderDefault = "default"
	OrderNewest  = "newest"
	OrderOldest  = "oldest"

	OrderRatingDesc = "ratingDesc"
	OrderPriceAsc   = "priceAsc"
	OrderPriceDesc  = "priceDesc"

	ColumnsAuto = "auto"
)

const (
	maxPickedProducts = 50
	defaultLimit      = 12
	maxLimit          = 100
	defaultCurrency   = "¥"
	defaultTitleTag   = "h3"

	MaxPageSize = 60
	MaxPage     = 100

	// 静态录入的硬上限：一次手工灌入几十条已经超出「手工条目」的语义，
	// 再多就该走数据源绑定。检查器的数组面板与 Validate 共用这个常量。
	MaxStaticItems = 12

	DataModeStatic     = "static"
	DataModeCollection = "collection"
)

// StaticItem 是静态录入的一条商品。字段保持扁平字符串，
// 与集合项的 JSON 字符串字段同口径，复用同一套卡片解析逻辑。
type StaticItem struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Title        string `json:"title,omitempty" l10n:"-"`
	Subtitle     string `json:"subtitle,omitempty" ct:"text,maxlen=240,sec=content,label=商品摘要" l10n:"plain"`
	Image        string `json:"image,omitempty" ct:"media,maxlen=400,sec=content,label=主图" l10n:"-"`
	HoverImage   string `json:"hoverImage,omitempty" ct:"media,maxlen=400,sec=content,label=悬停第二图" l10n:"-"`
	ImageAlt     string `json:"imageAlt,omitempty" ct:"text,maxlen=80,sec=content,label=主图说明" l10n:"-"`
	Brand        string `json:"brand,omitempty" ct:"text,maxlen=60,sec=content,label=品牌" l10n:"-"`
	Price        string `json:"price,omitempty" ct:"text,maxlen=40,sec=content,label=价格" l10n:"-"`
	ComparePrice string `json:"comparePrice,omitempty" ct:"text,maxlen=40,sec=content,label=划线价" l10n:"-"`
	Tags         string `json:"tags,omitempty" ct:"text,maxlen=120,sec=content,label=标签（逗号分隔）" l10n:"text"`
	Link         string `json:"link,omitempty" ct:"text,maxlen=200,sec=content,label=链接" l10n:"-"`
}

var fieldPathRe = regexp.MustCompile(`^(item|product)\.[a-z][a-zA-Z0-9_]*$`)

// CarouselPerView 可显示下一卡的一部分。未设置的断点保留原轮播的列宽行为。
type CarouselPerView struct {
	Desktop float64 `json:"desktop,omitempty" ct:"number,min=0,max=12,sec=layout,label=桌面每屏商品数,showif=layout:carousel,help=填1至12，可含小数，填0使用桌面列数"`
	Tablet  float64 `json:"tablet,omitempty" ct:"number,min=0,max=12,sec=layout,label=平板每屏商品数,showif=layout:carousel,help=填1至12，可含小数，填0显示两项"`
	Mobile  float64 `json:"mobile,omitempty" ct:"number,min=0,max=12,sec=layout,label=手机每屏商品数,showif=layout:carousel,help=填1至12，可含小数，填0使用原手机卡宽"`
}

type Props struct {
	// DataMode 决定取数路径：static 走手工条目，collection 走集合源。
	DataMode string `json:"dataMode,omitempty" ct:"select,collection=后台商品,static=手填卡片,default=collection,sec=content,label=来源" l10n:"-"`

	// StaticItems 是静态录入的商品条目；检查器原生重复项面板可增删改。
	StaticItems []StaticItem `json:"staticItems,omitempty"`

	CollectionSource string `json:"collectionSource,omitempty" ct:"select,=未选择,content:product=商品列表,default=content:product,sec=collection,label=数据源,showif=dataMode:collection" l10n:"-"`

	PickedIDs       string `json:"pickedIds,omitempty" ct:"productpicker,sec=collection,label=指定商品" l10n:"-"`
	CollectionLimit int    `json:"collectionLimit,omitempty" ct:"slider,min=1,max=100,step=1,default=12,sec=collection,label=取几条"`

	FilterStatus string `json:"filterStatus,omitempty" ct:"select,draft=草稿,published=已发布,archived=已归档,default=published,sec=collection,label=状态" l10n:"-"`

	RelatedTo string `json:"relatedTo,omitempty" ct:"select,=无,current=当前商品关联,default=,sec=collection,label=关联推荐" l10n:"-"`

	FilterFromArchive string `json:"filterFromArchive,omitempty" ct:"select,=关闭,on=开启,default=,sec=collection,label=跟随页面" l10n:"-"`
	FilterCategoryID  string `json:"filterCategoryId,omitempty" ct:"entityref,category,sec=collection,label=分类" l10n:"-"`

	FilterCategoryIDs  string `json:"filterCategoryIds,omitempty" ct:"multientityref,category,maxlen=500,sec=collection,label=分类 id 列表" l10n:"-"`
	FilterCategoryMode string `json:"filterCategoryMode,omitempty" ct:"select,=具备任一,any=具备任一,all=同时具备全部,default=,sec=collection,label=多分类语义" l10n:"-"`
	FilterBrandID      string `json:"filterBrandId,omitempty" ct:"entityref,brand,sec=collection,label=品牌" l10n:"-"`

	FilterBrandIDs  string `json:"filterBrandIds,omitempty" ct:"multientityref,brand,maxlen=500,sec=collection,label=品牌 id 列表" l10n:"-"`
	FilterBrandMode string `json:"filterBrandMode,omitempty" ct:"select,=具备任一,any=具备任一,all=同时具备全部,default=,sec=collection,label=多品牌语义" l10n:"-"`
	FilterTagID     string `json:"filterTagId,omitempty" ct:"entityref,tag,sec=collection,label=标签" l10n:"-"`

	FilterTagIDs string `json:"filterTagIds,omitempty" ct:"multientityref,tag,maxlen=500,sec=collection,label=标签 id 列表" l10n:"-"`

	FilterTagMode string `json:"filterTagMode,omitempty" ct:"select,=具备任一,any=具备任一,all=同时具备全部,default=,sec=collection,label=多标签语义" l10n:"-"`

	OnlyOnSale string `json:"onlyOnSale,omitempty" ct:"select,=不限,on=只看在售,default=,sec=collection,label=在售" l10n:"-"`

	FilterOptionKey   string `json:"filterOptionKey,omitempty" ct:"-" l10n:"-"`
	FilterOptionValue string `json:"filterOptionValue,omitempty" ct:"-" l10n:"-"`

	PageSize int `json:"pageSize,omitempty" ct:"slider,min=0,max=60,step=1,sec=collection,label=每页条数"`

	Page int `json:"page,omitempty" ct:"number,min=1,max=100,sec=collection,label=页码"`

	Filters string `json:"filters,omitempty" ct:"text,maxlen=120,sec=collection,label=筛选栏维度" l10n:"-"`

	FilterPosition string `json:"filterPosition,omitempty" ct:"select,left=左侧,right=右侧,top=顶部,default=left,sec=collection,label=筛选位置" l10n:"-"`
	FilterCollapse string `json:"filterCollapse,omitempty" ct:"select,=自动,open=展开,closed=收起,default=,sec=collection,label=默认展开" l10n:"-"`

	CategoryMulti string `json:"categoryMulti,omitempty" ct:"select,=多选,off=单选,default=,sec=collection,label=分类多选" l10n:"-"`

	CaretIcon string `json:"caretIcon,omitempty" ct:"select,chevron-right=默认箭头,dot=圆点,square=方块,none=无图标,default=chevron-right,sec=collection,label=折叠图标" l10n:"-"`

	PriceRanges string `json:"priceRanges,omitempty" ct:"rangelist,maxlen=200,sec=collection,label=预设价格档位" l10n:"-"`

	PriceSlider string `json:"priceSlider,omitempty" ct:"select,=随价格配置,on=开启,off=关闭,default=,sec=collection,label=价格滑块" l10n:"-"`

	PriceBounds string `json:"priceBounds,omitempty" ct:"text,maxlen=32,sec=collection,label=滑块边界" l10n:"-"`

	Toolbar string `json:"toolbar,omitempty" ct:"text,maxlen=120,sec=collection,label=工具条" l10n:"-"`

	PushQuery string `json:"pushQuery,omitempty" ct:"-" l10n:"-"`

	FilterMinPrice string `json:"filterMinPrice,omitempty" ct:"text,maxlen=16,sec=collection,label=最低价" l10n:"-"`
	FilterMaxPrice string `json:"filterMaxPrice,omitempty" ct:"text,maxlen=16,sec=collection,label=最高价" l10n:"-"`

	RatingOptions string `json:"ratingOptions,omitempty" ct:"text,maxlen=64,sec=collection,label=评分档位" l10n:"-"`

	FilterMinRating string `json:"filterMinRating,omitempty" ct:"text,maxlen=8,sec=collection,label=最低评分" l10n:"-"`

	FilterOptions string `json:"filterOptions,omitempty" ct:"multientityref,attribute,maxlen=500,sec=collection,label=属性" l10n:"-"`

	OrderBy string `json:"orderBy,omitempty" ct:"select,=默认（排序号）,newest=最新创建,oldest=最早创建,priceAsc=价格从低到高,priceDesc=价格从高到低,ratingDesc=评分最高,default=,sec=collection,label=排序" l10n:"-"`

	Layout string `json:"layout,omitempty" ct:"select,grid=网格,list=列表,pagedGrid=分页网格,carousel=轮播,default=grid,sec=layout,label=布局" l10n:"-"`

	Columns       string `json:"columns,omitempty" ct:"select,auto=自适应,1=一列,2=两列,3=三列,4=四列,5=五列,6=六列,7=七列,8=八列,9=九列,10=十列,11=十一列,12=十二列,default=auto,sec=layout,label=桌面列数,showif=layout:grid|pagedGrid|carousel" l10n:"-"`
	ColumnsTablet string `json:"columnsTablet,omitempty" ct:"select,=继承桌面,1=一列,2=两列,3=三列,4=四列,5=五列,6=六列,7=七列,8=八列,9=九列,10=十列,11=十一列,12=十二列,sec=layout,label=平板列数,showif=layout:grid|pagedGrid" l10n:"-"`
	ColumnsMobile string `json:"columnsMobile,omitempty" ct:"select,=一列(默认),1=一列,2=两列,3=三列,4=四列,5=五列,6=六列,7=七列,8=八列,9=九列,10=十列,11=十一列,12=十二列,sec=layout,label=手机列数,showif=layout:grid|pagedGrid" l10n:"-"`

	Gap               string          `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=layout,label=卡片间距" l10n:"-"`
	CarouselPerView   CarouselPerView `json:"carouselPerView,omitempty" ct:"group"`
	CarouselGapTablet string          `json:"carouselGapTablet,omitempty" ct:"dimension,maxlen=20,sec=layout,label=平板轮播间距,showif=layout:carousel" l10n:"-"`
	CarouselGapMobile string          `json:"carouselGapMobile,omitempty" ct:"dimension,maxlen=20,sec=layout,label=手机轮播间距,showif=layout:carousel" l10n:"-"`

	CardSkin string `json:"cardSkin,omitempty" ct:"select,=现代浅底(默认),bordered=精修描边卡,minimal=极简纯排,compact=侧栏迷你横卡,split=画册图下分栏,centered=品牌居中排列,overlay=海报叠字,inset=悬浮纸签,bar=通栏快览,journal=说明卡,rail=侧签价格,reveal=悬浮摘要,sec=style,label=卡片皮肤" l10n:"-"`

	ImageRatio string `json:"imageRatio,omitempty" ct:"select,=4:3(默认),1/1=1:1方形,3/4=3:4服饰竖图,16/9=16:9宽屏,sec=style,label=主图比例" l10n:"-"`
	ObjectFit  string `json:"objectFit,omitempty" ct:"select,contain=完整,cover=铺满,default=contain,sec=style,label=填充方式" l10n:"-"`

	TitleLines int `json:"titleLines,omitempty" ct:"int,min=0,max=4,sec=style,label=标题最多行数(0不限)"`

	CardBg string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`

	CardRadius string `json:"cardRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`

	PriceColor string `json:"priceColor,omitempty" ct:"color,maxlen=200,sec=style,label=现价颜色" l10n:"-"`

	EmptyText string `json:"emptyText,omitempty" ct:"text,maxlen=50,sec=content,label=空态文案" l10n:"-"`

	ShowDiscountBadge bool `json:"showDiscountBadge,omitempty" ct:"bool,sec=content,label=显示折扣角标(-XX%)"`

	HoverSecondImage bool `json:"hoverSecondImage,omitempty" ct:"bool,sec=content,label=悬停切换第二张附图"`

	ShowOptions bool `json:"showOptions,omitempty" ct:"bool,sec=content,label=显示首组规格标签,showif=dataMode:collection"`
	ShowBrand   bool `json:"showBrand,omitempty" ct:"bool,sec=content,label=显示品牌名"`

	ImageField        string `json:"imageField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=主图字段" l10n:"-"`
	ImageAltField     string `json:"imageAltField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=主图 alt 字段" l10n:"-"`
	TitleField        string `json:"titleField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=标题字段" l10n:"-"`
	PriceField        string `json:"priceField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=价格字段" l10n:"-"`
	ComparePriceField string `json:"comparePriceField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=划线价字段" l10n:"-"`
	TagsField         string `json:"tagsField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=标签字段" l10n:"-"`
	LinkField         string `json:"linkField,omitempty" ct:"bindingfield,prefixes=item|product,maxlen=60,sec=content,label=链接字段" l10n:"-"`
	LinkPrefix        string `json:"linkPrefix,omitempty" ct:"text,maxlen=200,sec=content,label=链接前缀" l10n:"-"`

	// QuickView 开启商品卡片快速预览弹窗（可选的营销转化模式）。
	QuickView bool `json:"quickView,omitempty" ct:"bool,sec=content,label=快速预览弹窗"`

	QuickViewLabel string `json:"quickViewLabel,omitempty" ct:"text,maxlen=20,sec=content,label=快速预览按钮文字" l10n:"text"`

	ListPageLink string `json:"listPageLink,omitempty" ct:"text,maxlen=30,sec=content,label=列表页链接文案" l10n:"-"`
	Currency     string `json:"currency,omitempty" ct:"string,maxlen=8,sec=content,label=货币符号" l10n:"-"`
	TitleTag     string `json:"titleTag,omitempty" ct:"select,h2=二级标题,h3=三级标题,h4=四级标题,default=h3,sec=content,label=标题层级" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct {
	core.Atom[Props]
}

func (*Component) CardSource() string { return collectionSourceProduct }

func (c *Component) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.ValidateSelf(node, ids); err != nil {
		return err
	}
	return core.ValidateChildren(node, ids)
}

func (c *Component) ValidateSelf(node *core.Node, ids map[string]bool) error {
	// 复用商品属性约束，子树由统一递归入口逐项校验。
	local := *node
	local.Children = nil
	return c.Atom.Validate(&local, ids)
}

func (*Component) Actions() []core.ActionSpec {
	return []core.ActionSpec{{Key: "list", AllowedKinds: []core.ActionKind{core.ActionPage, core.ActionPresentation, core.ActionExternal}}}
}
func (*Component) RequiredActions() []string { return nil }

var Widget = &Component{Atom: core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:      Type,
		ValidateExtra: validateExtra,

		CollectionProp: "collectionSource",
		// 来源仅供新插入的组件使用，编译时不能为缺少来源的规则补值。
		ContentKeys:     []string{"dataMode", "collectionSource", "staticItems"},
		PaletteCategory: core.PaletteCategoryBasic,
		DisplayName:     "商品列表",
		Hint:            "显示后台已发布商品，也可手填卡片",
		DefaultProps: map[string]any{
			"dataMode":          DataModeCollection,
			"collectionSource":  collectionSourceProduct,
			"staticItems":       []any{},
			"collectionLimit":   8,
			"layout":            "grid",
			"columns":           "auto",
			"filterStatus":      "published",
			"imageField":        "item.images",
			"titleField":        "item.name",
			"priceField":        "item.priceRange",
			"comparePriceField": "item.comparePrice",
			"tagsField":         "item.tags",
			"linkField":         "item.url",
			"linkPrefix":        "",
			"currency":          "¥",
			"titleTag":          "h3",
			"emptyText":         "暂无商品",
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

// AlignedRepeater 让静态录入条目出现在检查器的重复项面板里，
// 不新增任何控件类型；Plain 表示条目只在 props 数组，没有子节点面板。
func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "staticItems", Field: "title", Noun: "商品", Label: "标题", AddText: "+ 添加商品",
		Extra: []core.RepeaterExtra{
			{Key: "image", Label: "主图", Kind: "media"},
			{Key: "hoverImage", Label: "悬停第二图", Kind: "media"},
			{Key: "imageAlt", Label: "主图说明", Kind: "text"},
			{Key: "subtitle", Kind: "text", Label: "商品摘要"},
			{Key: "brand", Label: "品牌", Kind: "text"},
			{Key: "price", Label: "价格", Kind: "text"},
			{Key: "comparePrice", Label: "划线价", Kind: "text"},
			{Key: "tags", Label: "标签（逗号分隔）", Kind: "text"},
			{Key: "link", Label: "链接", Kind: "url"},
		},
		Plain: true,
	}
}

// pickedProductIDs 保留首次选择顺序。只有空值恢复普通筛选，损坏的选择不能扩大取数范围。
func pickedProductIDs(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var ids []string
	seen := make(map[string]bool)
	for part := range strings.SplitSeq(raw, ",") {
		id := strings.ToLower(strings.TrimSpace(part))
		if len(id) != 36 || uuid.Validate(id) != nil {
			return nil, fmt.Errorf("指定商品的 UUID 无效")
		}
		if seen[id] {
			continue
		}
		if len(ids) == maxPickedProducts {
			return nil, fmt.Errorf("最多指定 %d 件商品", maxPickedProducts)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}

func validateExtra(p *Props, _ string) (err error) {
	if _, err := pickedProductIDs(p.PickedIDs); err != nil {
		return err
	}
	switch p.CardSkin {
	case "", "minimal", "compact", "bordered", "split", "centered", "overlay", "inset", "bar", "journal", "rail", "reveal":
	default:
		return fmt.Errorf("未知商品卡片样式 %q", p.CardSkin)
	}
	switch effectiveDataMode(p) {
	case DataModeStatic:
		if len(p.StaticItems) > MaxStaticItems {
			return fmt.Errorf("静态录入商品最多 %d 条", MaxStaticItems)
		}
		for i, item := range p.StaticItems {
			if strings.TrimSpace(item.Title) == "" {
				return fmt.Errorf("第 %d 条静态商品缺少标题", i+1)
			}
		}
	case DataModeCollection:
		if effectiveSource(p) == "" {
			return fmt.Errorf("数据源绑定需要选择集合源")
		}
	default:
		return fmt.Errorf("无效的取数模式 %q", p.DataMode)
	}
	switch effectiveSource(p) {
	case "", collectionSourceProduct:
	default:
		return fmt.Errorf("无效的集合源 %q（当前只支持 %s）", p.CollectionSource, collectionSourceProduct)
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

	switch p.Layout {
	case "", LayoutGrid, LayoutList, LayoutPagedGrid, LayoutCarousel:
	default:
		return fmt.Errorf("无效的布局 %q", p.Layout)
	}
	switch p.ObjectFit {
	case "", "contain", "cover":
	default:
		return fmt.Errorf("无效的主图填充方式 %q", p.ObjectFit)
	}
	switch p.OrderBy {
	case "", OrderNewest, OrderOldest, OrderPriceAsc, OrderPriceDesc, OrderRatingDesc:
	default:
		return fmt.Errorf("无效的排序 %q", p.OrderBy)
	}
	for _, gap := range []string{p.Gap, p.CarouselGapTablet, p.CarouselGapMobile} {
		if gap != "" && !core.IsSafeCSSValue(gap) {
			return fmt.Errorf("无效的卡片间距 %q", gap)
		}
	}
	for _, value := range []float64{p.CarouselPerView.Desktop, p.CarouselPerView.Tablet, p.CarouselPerView.Mobile} {
		if value != 0 && !validPerView(value) {
			return fmt.Errorf("轮播每屏商品数必须在 1~12 之间")
		}
	}
	if p.CardRadius != "" && !core.IsSafeCSSValue(p.CardRadius) {
		return fmt.Errorf("无效的卡片圆角 %q", p.CardRadius)
	}
	if p.CollectionLimit < 0 || p.CollectionLimit > maxLimit {
		return fmt.Errorf("取几条必须在 0~%d 之间（0 = 用默认值 %d）", maxLimit, defaultLimit)
	}

	for _, mode := range [][2]string{
		{p.FilterCategoryMode, "多分类"},
		{p.FilterBrandMode, "多品牌"},
		{p.FilterTagMode, "多标签"},
	} {
		switch mode[0] {
		case "", "any", "all":
		default:
			return fmt.Errorf("无效的%s语义 %q（any = 具备任一 / all = 同时具备全部）", mode[1], mode[0])
		}
	}
	switch p.OnlyOnSale {
	case "", "on":
	default:
		return fmt.Errorf("无效的在售开关 %q（空 = 不限 / on = 只看在售）", p.OnlyOnSale)
	}
	switch strings.TrimSpace(p.RelatedTo) {
	case "", "current":
	default:
		return fmt.Errorf("无效的关联推荐模式 %q（空 = 无 / current = 当前商品关联）", p.RelatedTo)
	}

	if len(p.FilterOptionKey) > 64 || len(p.FilterOptionValue) > 64 {
		return fmt.Errorf("商品属性名和属性值均不能超过 64 字节")
	}
	keySet := strings.TrimSpace(p.FilterOptionKey) != ""
	valueSet := strings.TrimSpace(p.FilterOptionValue) != ""
	if keySet != valueSet {
		return fmt.Errorf("属性筛选需要同时填写属性 key 与属性值 key（当前 key=%q value=%q）", p.FilterOptionKey, p.FilterOptionValue)
	}
	if p.PageSize < 0 || p.PageSize > MaxPageSize {
		return fmt.Errorf("每页条数必须在 0~%d 之间（0 = 不分页）", MaxPageSize)
	}
	if p.Page < 0 || p.Page > MaxPage {
		return fmt.Errorf("页码必须在 0~%d 之间（0 = 第 1 页）", MaxPage)
	}

	for _, name := range splitList(p.Filters) {
		if !filterBlockNames[name] && strings.TrimSpace(p.Filters) != "off" {
			return fmt.Errorf("未知的筛选栏维度 %q（可选：categories / brands / tags / attributes）", name)
		}
	}
	for _, name := range splitList(p.Toolbar) {
		if !toolbarItemNames[name] && strings.TrimSpace(p.Toolbar) != "off" {
			return fmt.Errorf("未知的工具条项 %q（可选：search / sort / pageSize / columns / onSale）", name)
		}
	}
	switch p.PriceSlider {
	case "", "on", "off":
	default:
		return fmt.Errorf("无效的价格滑块开关 %q（空 = 随价格配置 / on = 开启 / off = 关闭）", p.PriceSlider)
	}

	for _, raw := range splitList(p.PriceRanges) {
		if _, _, err := ParsePriceRange(raw); err != nil {
			return err
		}
	}

	for _, raw := range splitList(p.RatingOptions) {
		score, rerr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if rerr != nil || score < 0 || score > 5 {
			return fmt.Errorf("评分档位 %q 非法（应为 0~5 的数值）", raw)
		}
	}
	if _, _, err := EffectivePriceBounds(p); err != nil {
		return err
	}
	if keySet && (!optionKeyRe.MatchString(strings.TrimSpace(p.FilterOptionKey)) || !optionKeyRe.MatchString(strings.TrimSpace(p.FilterOptionValue))) {
		return fmt.Errorf("属性筛选的 key / 值形状非法（只允许字母数字下划线与连字符）")
	}

	for _, pair := range strings.Split(p.FilterOptions, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		key, values, ok := strings.Cut(pair, ":")
		key = strings.TrimSpace(key)
		if !ok || !optionKeyRe.MatchString(key) {
			return fmt.Errorf("多属性筛选项 %q 形状非法（期望 属性key:属性值key[,属性值key…]）", pair)
		}
		for _, value := range strings.Split(values, ",") {
			if value = strings.TrimSpace(value); !optionKeyRe.MatchString(value) {
				return fmt.Errorf("多属性筛选项 %q 形状非法（期望 属性key:属性值key[,属性值key…]）", pair)
			}
		}
	}
	return nil
}

var singleToMultiKey = map[string]string{
	filterKeyCategoryID: filterKeyCategoryIDs,
	filterKeyBrandID:    filterKeyBrandIDs,
	filterKeyTagID:      filterKeyTagIDs,
}

func mergeOptionValues(existing, extra string) string {
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, raw := range []string{existing, extra} {
		for _, value := range strings.Split(raw, ",") {
			value = strings.TrimSpace(value)
			if value == "" || seen[value] {
				continue
			}
			seen[value] = true
			out = append(out, value)
		}
	}
	return strings.Join(out, ",")
}

func effectiveDataMode(p *Props) string {
	if p != nil && strings.TrimSpace(p.DataMode) == DataModeCollection {
		return DataModeCollection
	}
	// 兼容历史节点：显式声明了集合源但没有 dataMode 时仍走数据源，
	// 不能让旧商品列表在升级后突然变成空态。
	if p != nil && strings.TrimSpace(p.DataMode) == "" && strings.TrimSpace(p.CollectionSource) != "" {
		return DataModeCollection
	}
	return DataModeStatic
}

func (c *Component) FieldBindings(node *core.Node) (refs []core.FieldRef, err error) {
	if node == nil {
		return nil, nil
	}
	p, uerr := core.DecodeProps[Props](node.Props)
	if uerr != nil {
		return nil, fmt.Errorf("props 反序列化失败: %w", uerr)
	}
	// 静态录入模式下字段槽位指向手工条目，不是实体字段绑定，不能自报为 FieldRef：
	// 普通页面没有内容解析器，自报会让页面保存/预览触发 422。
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

func effectiveFilterStatus(p *Props) string {
	if p != nil {
		if v := strings.TrimSpace(p.FilterStatus); v != "" {
			return v
		}
	}

	return "published"
}

func effectiveSource(p *Props) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.CollectionSource)
}

func effectiveLimit(p *Props) int {
	if p == nil || p.CollectionLimit <= 0 {
		return defaultLimit
	}
	if p.CollectionLimit > maxLimit {
		return maxLimit
	}
	return p.CollectionLimit
}

// 商品中心默认提供搜索和分类筛选；作者显式关闭时不再补齐。
// 只改渲染用的副本，切换回普通布局仍按原配置展示。
func (p *Props) catalogControls() Props {
	out := *p
	paged := effectiveLayout(p) == LayoutPagedGrid
	switch strings.TrimSpace(p.Filters) {
	case "off":
		out.Filters = ""
	case "":
		if paged {
			out.Filters = "categories,brands,tags,attributes"
		}
	}
	switch strings.TrimSpace(p.Toolbar) {
	case "off":
		out.Toolbar = ""
	case "":
		if paged {
			out.Toolbar = "search"
		}
	}
	if paged && p.PriceSlider == "" {
		out.PriceSlider = "on"
	}
	return out
}

func effectiveLayout(p *Props) string {
	if p != nil {
		switch p.Layout {
		case LayoutList, LayoutPagedGrid, LayoutCarousel:
			return p.Layout
		}
	}
	return LayoutGrid
}

func columnCount(value string) int {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 12 || strconv.Itoa(n) != value {
		return 0
	}
	return n
}

func effectiveColumns(p *Props) string {
	if p != nil && columnCount(p.Columns) > 0 {
		return p.Columns
	}
	return ColumnsAuto
}

func effectiveOrder(p *Props) string {
	if p == nil {
		return OrderDefault
	}
	switch p.OrderBy {

	case OrderNewest, OrderOldest, OrderPriceAsc, OrderPriceDesc, OrderRatingDesc:
		return p.OrderBy
	default:
		return OrderDefault
	}
}

func effectiveCurrency(p *Props) string {
	if p == nil || strings.TrimSpace(p.Currency) == "" {
		return defaultCurrency
	}
	return p.Currency
}

func effectiveTitleTag(p *Props) string {
	if p == nil {
		return defaultTitleTag
	}
	switch p.TitleTag {
	case "h2", "h3", "h4":
		return p.TitleTag
	default:
		return defaultTitleTag
	}
}

func EffectivePageSize(p *Props) int {
	if p == nil || p.PageSize <= 0 {
		return 0
	}
	if p.PageSize > 60 {
		return 60
	}
	return p.PageSize
}

// EffectivePage 返回组件的起始页码；禁用分页时始终取第一批商品。
func EffectivePage(p *Props) int {
	if p == nil || p.PageSize <= 0 || p.Page <= 1 {
		return 1
	}
	return p.Page
}

func effectiveListPageLinkText(p *Props) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.ListPageLink)
}

func effectiveEmptyText(p *Props) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(p.EmptyText)
}

func collectionFilter(p *Props) map[string]string {
	if p == nil {
		return nil
	}
	f := map[string]string{}

	for _, pair := range strings.Split(p.FilterOptions, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		key, values, ok := strings.Cut(pair, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}

		if merged := mergeOptionValues(f[optionFilterPrefix+key], strings.TrimSpace(values)); merged != "" {
			f[optionFilterPrefix+key] = merged
		}
	}
	if key, value := strings.TrimSpace(p.FilterOptionKey), strings.TrimSpace(p.FilterOptionValue); key != "" && value != "" {
		f[optionFilterPrefix+key] = value
	}

	if v := strings.TrimSpace(p.FilterMinRating); v != "" {
		f[filterKeyMinRating] = v
	}

	if v := strings.TrimSpace(p.FilterMinPrice); v != "" {
		f[filterKeyMinPrice] = v
	}
	if v := strings.TrimSpace(p.FilterMaxPrice); v != "" {
		f[filterKeyMaxPrice] = v
	}

	for _, multi := range [][4]string{
		{p.FilterCategoryIDs, filterKeyCategoryIDs, filterKeyCategoryMode, p.FilterCategoryMode},
		{p.FilterBrandIDs, filterKeyBrandIDs, filterKeyBrandMode, p.FilterBrandMode},
		{p.FilterTagIDs, filterKeyTagIDs, filterKeyTagMode, p.FilterTagMode},
	} {
		ids := strings.TrimSpace(multi[0])
		if ids == "" {
			continue
		}
		f[multi[1]] = ids
		if mode := strings.TrimSpace(multi[3]); mode == "all" {
			f[multi[2]] = mode
		}
	}
	if strings.TrimSpace(p.OnlyOnSale) == "on" {
		f[filterKeyOnSale] = "true"
	}
	for _, kv := range [][2]string{
		{filterKeyStatus, effectiveFilterStatus(p)},
		{filterKeyCategoryID, p.FilterCategoryID},
		{filterKeyBrandID, p.FilterBrandID},
		{filterKeyTagID, p.FilterTagID},
	} {
		v := strings.TrimSpace(kv[1])
		if v == "" {
			continue
		}

		if multiKey, ok := singleToMultiKey[kv[0]]; ok && f[multiKey] != "" {
			continue
		}
		f[kv[0]] = v
	}
	if len(f) == 0 {
		return nil
	}
	return f
}

//go:embed productlist.css
var productListCSS string

//go:embed catalog.css
var catalogCSS string

//go:embed quickview.css
var quickViewCSS string

func validPerView(value float64) bool {
	return value >= 1 && value <= 12
}

func visibleCards(value float64, fallback string) string {
	if !validPerView(value) {
		return fallback
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	if p == nil {
		p = &Props{}
	}
	layout := effectiveLayout(p)
	colsTablet, colsMobile := "", "1"
	if layout != LayoutList && layout != LayoutCarousel {
		if columnCount(p.ColumnsTablet) > 0 {
			colsTablet = p.ColumnsTablet
		}
		if columnCount(p.ColumnsMobile) > 0 {
			colsMobile = p.ColumnsMobile
		}
	}
	fit := "contain"
	if p.ObjectFit == "cover" {
		fit = "cover"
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
	carouselCols := "4"
	if columnCount(p.Columns) > 0 {
		carouselCols = p.Columns
	}
	desktopCount := visibleCards(p.CarouselPerView.Desktop, carouselCols)
	tabletCount := visibleCards(p.CarouselPerView.Tablet, "")
	mobileCount := visibleCards(p.CarouselPerView.Mobile, "")
	pageSize := EffectivePageSize(p)
	hasPager := pageSize > 0 && strings.TrimSpace(p.PickedIDs) == ""
	if effectiveDataMode(p) == DataModeStatic {
		hasPager = pageSize > 0 && layout != LayoutCarousel && len(p.StaticItems) > pageSize
	}
	staggerColumns := func(cols string) string {
		if layout == LayoutList || layout == LayoutCarousel {
			return "1"
		}
		return strconv.Itoa(max(1, columnCount(cols)))
	}
	vars := map[string]string{
		"hasPager":          core.BoolVar(hasPager),
		"isList":            core.BoolVar(layout == LayoutList),
		"isCarousel":        core.BoolVar(layout == LayoutCarousel),
		"cols":              columnsDecl(layout, effectiveColumns(p)),
		"carouselCols":      desktopCount,
		"carouselTablet":    tabletCount,
		"carouselMobile":    mobileCount,
		"carouselGapTablet": p.CarouselGapTablet,
		"carouselGapMobile": p.CarouselGapMobile,
		"colsTablet":        columnsDecl(layout, colsTablet),
		"colsMobile":        columnsDecl(layout, colsMobile),
		"countDesktop":      effectiveColumns(p),
		"staggerDesktop":    staggerColumns(effectiveColumns(p)),
		"staggerTablet":     staggerColumns(colsTablet),
		"staggerMobile":     staggerColumns(colsMobile),
		"countTablet":       colsTablet,
		"countMobile":       colsMobile,
		"gap":               strings.TrimSpace(p.Gap),
		"imgRatio":          ratio,
		"objectFit":         fit,
		"cropImage":         core.BoolVar(fit == "cover"),
		"whiteImage":        core.BoolVar(p.CardSkin != "minimal" && strings.TrimSpace(p.CardBg) == ""),
		"titleLines":        lines,
		"cardBg":            strings.TrimSpace(p.CardBg),
		"cardRadius":        strings.TrimSpace(p.CardRadius),
		"priceColor":        strings.TrimSpace(p.PriceColor),
		"skinBordered":      core.BoolVar(p.CardSkin == "bordered"),
		"skinMinimal":       core.BoolVar(p.CardSkin == "minimal"),
		"plainCard":         core.BoolVar(p.CardSkin == "" && p.CardBg == ""),
		"skinCompact":       core.BoolVar(p.CardSkin == "compact"),
		"skinOverlay":       core.BoolVar(layout != LayoutList && p.CardSkin == "overlay"),
		"skinInset":         core.BoolVar(layout != LayoutList && p.CardSkin == "inset"),
		"skinBar":           core.BoolVar(p.CardSkin == "bar"),
		"skinJournal":       core.BoolVar(p.CardSkin == "journal"),
		"skinRail":          core.BoolVar(layout != LayoutList && p.CardSkin == "rail"),
		"skinReveal":        core.BoolVar(layout != LayoutList && p.CardSkin == "reveal"),
		"showOptions":       core.BoolVar(p.ShowOptions),
		"skinSplit":         core.BoolVar(p.CardSkin == "split"),
		"skinCentered":      core.BoolVar(p.CardSkin == "centered"),
		"hoverSecond":       core.BoolVar(p.HoverSecondImage),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, productListCSS, vars); err != nil {
		core.ReportCSSCompileFailure("productlist", err)
		return
	}
	if effectiveDataMode(p) == DataModeCollection && strings.TrimSpace(p.PickedIDs) == "" {
		controls := p.catalogControls()
		if controls.Filters != "" || controls.Toolbar != "" || controls.PriceRanges != "" || controls.RatingOptions != "" || priceSliderVisible(&controls, nil) {
			if err := core.ApplyComponentCSS(b, sel, catalogCSS); err != nil {
				core.ReportCSSCompileFailure("productlist", err)
			}
		}
	}
	if p.hasQuickView() {
		if err := core.ApplyComponentCSS(b, sel, quickViewCSS); err != nil {
			core.ReportCSSCompileFailure("productlist", err)
		}
	}
}

func columnsDecl(layout, cols string) string {
	if layout == LayoutList || cols == "1" {
		return "1fr"
	}
	if columnCount(cols) > 0 {
		return "repeat(" + cols + ", minmax(0, 1fr))"
	}
	return "repeat(auto-fill, minmax(min(100%, 15rem), 1fr))"
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"item": "sky-product-list-item", "image": "sky-product-list-media", "title": "sky-product-list-title", "price": "sky-product-list-price-row", "badge": "sky-product-list-tags"})
	core.RegisterTemplate("product_list", productlistTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initProductQuickView"},
		Feats:  []string{"data-quick-view"},
		Source: productListEnhanceJS,
	})
}

//go:embed assets/enhance.js
var productListEnhanceJS string

//go:embed product_list.html
var productlistTemplate string
