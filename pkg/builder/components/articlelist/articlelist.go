package articlelist

import (
	_ "embed"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.articleList"

const SourceArticle = "content:article"

// Display 是呈现方式。carousel 复用 core.imagecarousel 的 DOM 契约与脚本：
// 根节点带 sky-ifc 与同一套 data-* 属性，脚本按 [data-imgcarousel] 全局初始化，
// 因此这里不新增任何 JS。
const (
	DisplayGrid     = "grid"
	DisplayList     = "list"
	DisplayPaged    = "paged"
	DisplayCarousel = "carousel"
)

// OrderBy 取值。custom = 按「指定文章」的勾选顺序；没勾文章时退化成默认顺序。
const (
	OrderNewest = "newest"
	OrderOldest = "oldest"
	OrderCustom = "custom"
)

// Skin 是博客卡片的六种杂志设计。
const (
	SkinDefault   = "default"
	SkinHover     = "hover"
	SkinOverlay   = "overlay"
	SkinMinimal   = "minimal"
	SkinChess     = "chess"
	SkinEditorial = "editorial"
)

// 轮播取值与 core.imagecarousel 完全同源：效果名、箭头形态与位置都要逐字一致，
// 否则同一份脚本的 CSS 分派与图标选择会对不上。
const (
	EffectSlide     = "slide"
	EffectFade      = "fade"
	EffectZoom      = "zoom"
	EffectCube      = "cube"
	EffectFlip      = "flip"
	EffectCoverflow = "coverflow"
	EffectParallax  = "parallax"
	EffectStack     = "stack"
	EffectIris      = "iris"
	EffectBlinds    = "blinds"
)

const (
	ArrowSolid   = "solid"
	ArrowSquare  = "square"
	ArrowGhost   = "ghost"
	ArrowOutline = "outline"

	ArrowInside  = "inside"
	ArrowOutside = "outside"
)

const (
	defaultLimit    = 6
	defaultColumns  = "3"
	defaultTitleTag = "h3"
	maxLimit        = 60

	defaultImageSize = "large"
	defaultPageSize  = 9
	maxPageSize      = 48
	maxOffset        = 100

	// 轮播默认值。效果默认淡入而不是平移：articlelist 的轮播根节点没有滚动容器，
	// 平移档的落位靠脚本对根节点 scrollTo，见 articlelist.css 头部说明。
	defaultEffect = EffectSlide
	defaultStep   = 1
	maxStep       = 6

	defaultPerViewDesktop = 3
	maxPerView            = 4

	defaultArrowSize = 40
	minArrowSize     = 8
	maxArrowSize     = 80

	defaultGap = "16px"

	maxAutoplaySeconds = 600

	// 手选 / 排除都是单行文本，超过这个量级说明用错字段了。
	maxPickList = 60

	// 静态录入上限，与 productList 同口径。
	MaxStaticArticles = 16

	DataModeStatic     = "static"
	DataModeCollection = "collection"
)

// StaticArticle 是静态录入的一篇文章；字段与集合项同义，复用 buildCard。
type StaticArticle struct {
	ID string `json:"id,omitempty" l10n:"-"`

	Title         string `json:"title,omitempty" l10n:"-"`
	Slug          string `json:"slug,omitempty" ct:"text,maxlen=120,sec=content,label=链接 slug" l10n:"-"`
	FeaturedImage string `json:"featuredImage,omitempty" ct:"media,maxlen=400,sec=content,label=封面图" l10n:"-"`
	Excerpt       string `json:"excerpt,omitempty" ct:"text,maxlen=240,sec=content,label=摘要" l10n:"-"`
	Category      string `json:"category,omitempty" ct:"text,maxlen=60,sec=content,label=分类" l10n:"-"`
	Date          string `json:"date,omitempty" ct:"text,maxlen=40,sec=content,label=日期" l10n:"-"`
	Author        string `json:"author,omitempty" ct:"text,maxlen=60,sec=content,label=作者" l10n:"-"`
}

type Props struct {
	// DataMode 决定取数路径：static 走手工条目，collection 走集合源。
	DataMode string `json:"dataMode,omitempty" ct:"select,collection=后台文章,static=手填卡片,default=collection,sec=content,label=来源" l10n:"-"`

	// StaticItems 是静态录入的文章条目；检查器原生重复项面板可增删改。
	StaticItems []StaticArticle `json:"staticItems,omitempty"`

	CollectionSource string `json:"collectionSource,omitempty" ct:"select,=未选择,content:article=文章列表,default=content:article,sec=collection,label=数据源,showif=dataMode:collection" l10n:"-"`
	CollectionLimit  int    `json:"collectionLimit,omitempty" ct:"slider,min=1,max=60,step=1,default=6,sec=collection,label=取几条"`
	OrderBy          string `json:"orderBy,omitempty" ct:"select,=默认,newest=最新创建,oldest=最早创建,custom=自定义顺序,default=,sec=collection,label=排序" l10n:"-"`
	Category         string `json:"category,omitempty" ct:"text,maxlen=100,sec=collection,label=分类" l10n:"-"`
	PickedIDs        string `json:"pickedIds,omitempty" ct:"articlepicker,sec=collection,label=指定文章" l10n:"-"`
	Exclude          string `json:"exclude,omitempty" ct:"text,maxlen=200,sec=collection,label=排除" l10n:"-"`
	Offset           int    `json:"offset,omitempty" ct:"slider,min=0,max=100,step=1,sec=collection,label=偏移"`

	Display       string `json:"display,omitempty" ct:"select,grid=网格,list=列表,paged=分页网格,carousel=轮播,default=grid,sec=layout,label=布局模式" l10n:"-"`
	Columns       string `json:"columns,omitempty" ct:"select,auto=自适应,2=两列,3=三列,4=四列,5=五列,6=六列,default=auto,sec=layout,label=桌面列数,showif=display:grid|paged" l10n:"-"`
	ColumnsTablet string `json:"columnsTablet,omitempty" ct:"select,=继承桌面,1=一列,2=两列,3=三列,sec=layout,label=平板列数,showif=display:grid|paged" l10n:"-"`
	ColumnsMobile string `json:"columnsMobile,omitempty" ct:"select,=一列(默认),1=一列,2=两列,sec=layout,label=手机列数,showif=display:grid|paged" l10n:"-"`
	CardGap       string `json:"cardGap,omitempty" ct:"dimension,maxlen=20,default=1.5rem,sec=layout,label=卡片间距,showif=display:grid|list|paged" l10n:"-"`
	TitleTag      string `json:"titleTag,omitempty" ct:"select,h2=二级标题,h3=三级标题,h4=四级标题,default=h3,sec=content,label=标题层级" l10n:"-"`
	// Skin 的「默认」用空值选项：parseControlTag 把 default= 前缀当成控件默认值解析，
	// 选项值写 default=默认 会被吃成 Default 而不是可选项。代码把 ""/default 都当默认皮肤。
	Skin string `json:"skin,omitempty" ct:"select,=默认,hover=悬停放大,overlay=图文叠加,minimal=极简,chess=奇偶交错图文(WoodMart),editorial=杂志社论风,default=,sec=style,label=博客设计" l10n:"-"`

	// 分页（display=paged）：数据仍全量静态渲染，组件自带脚本做页内切分。
	PageSize int `json:"pageSize,omitempty" ct:"slider,min=1,max=48,step=1,default=9,sec=style,label=每页项目数,showif=display:paged"`

	// 轮播（display=carousel）：字段与 core.imagecarousel 同义，取值也照抄，
	// 这样两个组件的 DOM 契约完全重合，轮播脚本一行都不用改。
	Effect         string  `json:"effect,omitempty" ct:"select,slide=平移,fade=淡入淡出,zoom=缩放淡入,cube=3D立方体,flip=立体翻转,coverflow=封面流,parallax=视差,stack=卡片堆叠,iris=圆形揭示,blinds=百叶窗,default=slide,sec=carousel,label=切换效果,help=立方体/翻转/封面流/视差/卡片堆叠只在每屏一张时生效，多张时按平移处理。" l10n:"-"`
	PerViewDesktop int     `json:"perViewDesktop,omitempty" ct:"int,min=0,max=4,sec=layout,label=桌面端每屏篇数,showif=display:carousel"`
	PerViewTablet  int     `json:"perViewTablet,omitempty" ct:"int,min=0,max=4,sec=layout,label=平板端每屏篇数,showif=display:carousel"`
	PerViewMobile  int     `json:"perViewMobile,omitempty" ct:"int,min=0,max=4,sec=layout,label=手机端每屏篇数,showif=display:carousel"`
	SlidesToScroll int     `json:"slidesToScroll,omitempty" ct:"slider,min=1,max=6,default=1,sec=carousel,label=一次切换几篇,showif=display:carousel"`
	Autoplay       float64 `json:"autoplay,omitempty" ct:"number,sec=carousel,label=自动播放间隔(秒),showif=display:carousel"`
	Loop           bool    `json:"loop,omitempty" ct:"bool,sec=carousel,label=循环播放,showif=display:carousel"`
	ShowArrows     bool    `json:"showArrows,omitempty" ct:"bool,sec=carousel,label=显示箭头,showif=display:carousel"`
	ShowDots       bool    `json:"showDots,omitempty" ct:"bool,sec=carousel,label=显示圆点,showif=display:carousel"`
	Gap            string  `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=layout,label=篇间距,showif=display:carousel" l10n:"-"`
	ArrowSize      int     `json:"arrowSize,omitempty" ct:"slider,min=8,max=80,default=40,sec=carousel,label=箭头尺寸(px),showif=display:carousel"`
	ArrowStyle     string  `json:"arrowStyle,omitempty" ct:"select,solid=实心圆,square=方形,ghost=纯图标,outline=描边,default=solid,sec=carousel,label=箭头样式,showif=display:carousel" l10n:"-"`
	ArrowPosition  string  `json:"arrowPosition,omitempty" ct:"select,inside=压在卡片上,outside=容器外两侧,default=inside,sec=carousel,label=箭头位置,showif=display:carousel" l10n:"-"`
	ArrowBg        string  `json:"arrowBg,omitempty" ct:"color,maxlen=100,sec=carousel,label=箭头底色,showif=display:carousel" l10n:"-"`

	ShowImage    string `json:"showImage,omitempty" ct:"select,on=显示,off=隐藏,default=on,sec=content,label=封面图" l10n:"-"`
	ShowExcerpt  string `json:"showExcerpt,omitempty" ct:"select,on=显示,off=隐藏,default=on,sec=content,label=摘要" l10n:"-"`
	ExcerptLines int    `json:"excerptLines,omitempty" ct:"slider,min=0,max=6,step=1,sec=content,label=摘要行数"`
	// 公开产物没有图片缩放端点（全仓无图片代理），ImageSize 只能改展示框的比例与裁切。
	ImageSize          string `json:"imageSize,omitempty" ct:"select,thumbnail=缩略图,medium=中图,large=大图,full=原图,default=large,sec=content,label=图片尺寸" l10n:"-"`
	ShowMeta           string `json:"showMeta,omitempty" ct:"select,on=显示,off=隐藏,default=on,sec=content,label=元信息" l10n:"-"`
	ShowCategoryFilter bool   `json:"showCategoryFilter,omitempty" ct:"bool,sec=content,label=显示顶部分类筛选栏,showif=display:grid|list"`
	ShowReadTime       bool   `json:"showReadTime,omitempty" ct:"bool,sec=content,label=显示预计阅读时长"`
	ShowDateBadge      bool   `json:"showDateBadge,omitempty" ct:"bool,sec=content,label=封面左上角日期章"`
	Label              string `json:"label,omitempty" ct:"text,maxlen=30,sec=content,label=链接文案" l10n:"text"`

	LinkPrefix string `json:"linkPrefix,omitempty" ct:"text,maxlen=80,sec=content,label=链接前缀" l10n:"-"`
	EmptyText  string `json:"emptyText,omitempty" ct:"text,maxlen=50,sec=content,label=空态文案" l10n:"text"`

	CardBg      string `json:"cardBg,omitempty" ct:"color,maxlen=200,sec=style,label=卡片底色" l10n:"-"`
	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=style,label=卡片边框色" l10n:"-"`
	CardRadius  string `json:"cardRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var articlelistLegacyKeys = []core.LegacyKey{
	{From: "linkText", To: "label"},
}

func (p *Props) NormalizeLegacy(raw json.RawMessage) error {
	return core.ApplyLegacyKeysInto(raw, p, articlelistLegacyKeys)
}

func (p *Props) LegacyKeys() []core.LegacyKey { return articlelistLegacyKeys }

type Component struct{}

func (c *Component) CollectionProp() string { return "collectionSource" }

// AlignedRepeater 让静态文章条目出现在检查器的重复项面板里。
func (c *Component) AlignedRepeater() core.AlignedRepeaterSpec {
	return core.AlignedRepeaterSpec{
		AlignKey: "staticItems", Field: "title", Noun: "文章", Label: "标题", AddText: "+ 添加文章",
		Extra: []core.RepeaterExtra{
			{Key: "slug", Label: "链接 slug", Kind: "text"},
			{Key: "featuredImage", Label: "封面图", Kind: "media"},
			{Key: "excerpt", Label: "摘要", Kind: "text"},
			{Key: "category", Label: "分类", Kind: "text"},
			{Key: "date", Label: "日期", Kind: "text"},
			{Key: "author", Label: "作者", Kind: "text"},
		},
		Plain: true,
	}
}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		// 来源仅供新插入的组件使用，编译时不能为缺少来源的规则补值。
		ContentKeys: []string{"dataMode", "collectionSource", "staticItems"},

		DefaultProps: map[string]any{
			"dataMode":         DataModeCollection,
			"staticItems":      []any{},
			"collectionSource": SourceArticle,
			"collectionLimit":  defaultLimit,
			"display":          DisplayGrid,
			"columns":          defaultColumns,
			"titleTag":         defaultTitleTag,
			"showImage":        "on",
			"showExcerpt":      "on",
			"showMeta":         "on",
			"imageSize":        defaultImageSize,
			"pageSize":         defaultPageSize,
			// 轮播默认值：拖进来选中「轮播」就有内容，不用再逐项填。
			"effect":         defaultEffect,
			"perViewDesktop": defaultPerViewDesktop,
			"slidesToScroll": defaultStep,
			"showArrows":     true,
			"showDots":       true,
			"arrowPosition":  ArrowInside,
			"arrowStyle":     ArrowSolid,
		},
		DisplayName: "文章列表",
		Hint:        "显示后台已发布文章，也可手填卡片",
	}
}

func (*Component) CardSource() string { return SourceArticle }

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
	if err = core.ValidateAdvanced(&p.Advanced, node.ID, ids); err != nil {
		return err
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}

	switch effectiveDataMode(&p) {
	case DataModeStatic:
		if len(p.StaticItems) > MaxStaticArticles {
			return fmt.Errorf("节点 %s: 静态录入文章最多 %d 条", node.ID, MaxStaticArticles)
		}
	case DataModeCollection:
		if strings.TrimSpace(p.CollectionSource) == "" {
			return fmt.Errorf("节点 %s: 数据源绑定需要选择文章集合", node.ID)
		}
	default:
		return fmt.Errorf("节点 %s: 无效的取数模式 %q", node.ID, p.DataMode)
	}
	if s := strings.TrimSpace(p.CollectionSource); s != "" && s != SourceArticle {
		return fmt.Errorf("节点 %s: 数据源 %q 不支持（当前只认 content:article）", node.ID, s)
	}
	if p.CollectionLimit < 0 || p.CollectionLimit > maxLimit {
		return fmt.Errorf("节点 %s: 取几条 %d 超出 0~%d", node.ID, p.CollectionLimit, maxLimit)
	}
	if p.Offset < 0 || p.Offset > maxOffset {
		return fmt.Errorf("节点 %s: 偏移 %d 超出 0~%d", node.ID, p.Offset, maxOffset)
	}
	if p.PageSize < 0 || p.PageSize > maxPageSize {
		return fmt.Errorf("节点 %s: 每页项目数 %d 超出 0~%d", node.ID, p.PageSize, maxPageSize)
	}
	if n := len(splitIDList(p.PickedIDs)); n > maxPickList {
		return fmt.Errorf("节点 %s: 指定文章 %d 条超出上限 %d", node.ID, n, maxPickList)
	}
	if n := len(splitIDList(p.Exclude)); n > maxPickList {
		return fmt.Errorf("节点 %s: 排除 %d 条超出上限 %d", node.ID, n, maxPickList)
	}
	switch effectiveDisplay(&p) {
	case DisplayGrid, DisplayList, DisplayPaged, DisplayCarousel:
	default:
		return fmt.Errorf("节点 %s: 呈现方式 %q 不支持", node.ID, p.Display)
	}
	if p.SlidesToScroll < 0 || p.SlidesToScroll > maxStep {
		return fmt.Errorf("节点 %s: 一次切换几篇 %d 超出 0~%d", node.ID, p.SlidesToScroll, maxStep)
	}
	for _, pv := range []int{p.PerViewDesktop, p.PerViewTablet, p.PerViewMobile} {
		if pv < 0 || pv > maxPerView {
			return fmt.Errorf("节点 %s: 每屏篇数 %d 超出 0~%d", node.ID, pv, maxPerView)
		}
	}
	if p.Autoplay < 0 || p.Autoplay > maxAutoplaySeconds {
		return fmt.Errorf("节点 %s: 自动播放间隔 %v 超出 0~%d 秒", node.ID, p.Autoplay, maxAutoplaySeconds)
	}
	if p.ArrowSize != 0 && (p.ArrowSize < minArrowSize || p.ArrowSize > maxArrowSize) {
		return fmt.Errorf("节点 %s: 箭头尺寸 %d 超出 %d~%d", node.ID, p.ArrowSize, minArrowSize, maxArrowSize)
	}
	if eff := effectOf(&p); !isKnownEffect(eff) {
		return fmt.Errorf("节点 %s: 切换效果 %q 不支持", node.ID, p.Effect)
	}
	if p.CardGap != "" && !core.IsSafeCSSValue(p.CardGap) {
		return fmt.Errorf("节点 %s: 卡片间距 %q 非法", node.ID, p.CardGap)
	}
	if p.CardRadius != "" && !core.IsSafeCSSValue(p.CardRadius) {
		return fmt.Errorf("节点 %s: 卡片圆角 %q 非法", node.ID, p.CardRadius)
	}
	return nil
}

// effectiveDataMode 收敛空值与历史节点：显式集合源且未声明模式时仍走数据源。
func effectiveDataMode(p *Props) string {
	if p != nil && strings.TrimSpace(p.DataMode) == DataModeCollection {
		return DataModeCollection
	}
	if p != nil && strings.TrimSpace(p.DataMode) == "" && strings.TrimSpace(p.CollectionSource) != "" {
		return DataModeCollection
	}
	return DataModeStatic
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

func effectiveOffset(p *Props) int {
	if p == nil || p.Offset <= 0 {
		return 0
	}
	if p.Offset > maxOffset {
		return maxOffset
	}
	return p.Offset
}

// effectiveDisplay 是呈现方式的生效值：空值与未知值都按网格出，避免旧数据打不开。
func effectiveDisplay(p *Props) string {
	if p == nil {
		return DisplayGrid
	}
	switch p.Display {
	case DisplayList, DisplayPaged, DisplayCarousel:
		return p.Display
	default:
		return DisplayGrid
	}
}

func effectiveColumns(p *Props) string {
	if effectiveDisplay(p) == DisplayList {
		return "1"
	}
	if p == nil {
		return defaultColumns
	}
	switch p.Columns {
	case "2", "3", "4", "5", "6":
		return p.Columns
	default:
		return "auto"
	}
}

func gridTemplateColumns(display, cols string) string {
	if display == DisplayList {
		return "1fr"
	}
	switch cols {
	case "2":
		return "repeat(2, minmax(0, 1fr))"
	case "3":
		return "repeat(3, minmax(0, 1fr))"
	case "4":
		return "repeat(4, minmax(0, 1fr))"
	case "5":
		return "repeat(5, minmax(0, 1fr))"
	case "6":
		return "repeat(6, minmax(0, 1fr))"
	default:

		return "repeat(auto-fill, minmax(min(100%, 16rem), 1fr))"
	}
}

func effectiveTitleTag(p *Props) string {
	if p != nil {
		switch p.TitleTag {
		case "h2", "h3", "h4":
			return p.TitleTag
		}
	}
	return defaultTitleTag
}

func effectiveLines(p *Props) int {
	if p == nil || p.ExcerptLines < 0 {
		return 0
	}
	if p.ExcerptLines > 6 {
		return 6
	}
	return p.ExcerptLines
}

func effectiveSkin(p *Props) string {
	if p != nil {
		switch p.Skin {
		case SkinHover, SkinOverlay, SkinMinimal, SkinChess, SkinEditorial:
			return p.Skin
		}
	}
	return SkinDefault
}

func effectivePageSize(p *Props) int {
	if p == nil || p.PageSize <= 0 {
		return defaultPageSize
	}
	if p.PageSize > maxPageSize {
		return maxPageSize
	}
	return p.PageSize
}

// effectOf 返回生效效果：未知值回落到默认（Validate 另行拦截非法值）。
func effectOf(p *Props) string {
	if p == nil {
		return defaultEffect
	}
	if isKnownEffect(p.Effect) {
		return p.Effect
	}
	return defaultEffect
}

func isKnownEffect(v string) bool {
	switch v {
	case EffectSlide, EffectFade, EffectZoom, EffectCube, EffectFlip,
		EffectCoverflow, EffectParallax, EffectStack, EffectIris, EffectBlinds:
		return true
	}
	return false
}

// effectStackedOnly 是「每屏只能一张」的效果集合，与 core.imagecarousel 一致：
// 多张同屏时这些效果各自做 3D 位移，视觉必然错乱，渲染按平移处理（用户选的值原样保留）。
func effectStackedOnly(effect string) bool {
	switch effect {
	case EffectCube, EffectFlip, EffectCoverflow, EffectParallax, EffectStack:
		return true
	}
	return false
}

func effectiveStep(p *Props) int {
	if p == nil || p.SlidesToScroll <= 0 {
		return defaultStep
	}
	if p.SlidesToScroll > maxStep {
		return maxStep
	}
	return p.SlidesToScroll
}

// resolvePerView 与 core.imagecarousel 同口径：0 表示该端沿用上一档，
// 桌面档缺省补 1，最终返回三端生效值与其中最大值（最大值决定降级判定）。
func resolvePerView(p *Props) (desktop, tablet, mobile, maxPV int) {
	desktop = defaultPerViewDesktop
	if p != nil {
		if p.PerViewDesktop > 0 {
			desktop = p.PerViewDesktop
		}
		if p.PerViewTablet > 0 {
			tablet = p.PerViewTablet
		}
		if p.PerViewMobile > 0 {
			mobile = p.PerViewMobile
		}
	}
	if tablet <= 0 {
		tablet = desktop
	}
	if mobile <= 0 {
		mobile = tablet
	}
	maxPV = desktop
	if tablet > maxPV {
		maxPV = tablet
	}
	if mobile > maxPV {
		maxPV = mobile
	}
	return desktop, tablet, mobile, maxPV
}

func effectiveGap(p *Props) string {
	if p != nil {
		if t := strings.TrimSpace(p.Gap); t != "" {
			return t
		}
	}
	_, _, _, maxPV := resolvePerView(p)
	if maxPV <= 1 {
		return "0px"
	}
	return defaultGap
}

func arrowStyleOf(v string) string {
	switch v {
	case ArrowSquare, ArrowGhost, ArrowOutline:
		return v
	}
	return ArrowSolid
}

func arrowPositionOf(v string) string {
	if v == ArrowOutside {
		return ArrowOutside
	}
	return ArrowInside
}

func effectiveArrowSize(p *Props) int {
	if p == nil || p.ArrowSize <= 0 {
		return defaultArrowSize
	}
	if p.ArrowSize > maxArrowSize {
		return maxArrowSize
	}
	if p.ArrowSize < minArrowSize {
		return minArrowSize
	}
	return p.ArrowSize
}

func effectiveShowMeta(p *Props) bool {
	return p == nil || p.ShowMeta != "off"
}

func effectiveShowImage(p *Props) bool {
	return p == nil || p.ShowImage != "off"
}

func effectiveImageSize(p *Props) string {
	if p != nil {
		switch p.ImageSize {
		case "thumbnail", "medium", "full":
			return p.ImageSize
		}
	}
	return defaultImageSize
}

// imageRatio 是封面展示框的宽高比；full 返回空串，样式模板会整条省略 aspect-ratio。
func imageRatio(p *Props) string {
	switch effectiveImageSize(p) {
	case "thumbnail":
		return "1 / 1"
	case "medium":
		return "4 / 3"
	case "full":
		return ""
	default:
		return "16 / 9"
	}
}

// splitIDList 把「逗号/分号/空白」分隔的单行文本拆成小写去重的键列表，顺序保留。
func splitIDList(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	fields := strings.FieldsFunc(trimmed, func(r rune) bool {
		switch r {
		case ',', '，', ';', '；', '|', ' ', '\t', '\n', '\r':
			return true
		}
		return false
	})
	out := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		v := strings.ToLower(strings.TrimSpace(f))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// capKeys 把过长的键列表截到上限，避免手填几百个 id 时把构建拖慢。
func capKeys(keys []string, max int) []string {
	if max <= 0 || len(keys) <= max {
		return keys
	}
	return keys[:max]
}

//go:embed articlelist.css
var articlelistCSS string

//go:embed variants.css
var articleVariantsCSS string

//go:embed carousel.css
var articleTrackCSS string

var articleCarouselCSS = articleTrackCSS + core.CarouselCSS()

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	display := effectiveDisplay(p)
	colsTablet := ""
	colsMobile := "1fr"
	cardGap, cardBg, borderColor, cardRadius := "", "", "", ""
	hasCatFilter, hasDateBadge := false, false
	if p != nil {
		if display == DisplayGrid || display == DisplayPaged {
			switch p.ColumnsTablet {
			case "1", "2", "3":
				colsTablet = "repeat(" + p.ColumnsTablet + ", minmax(0, 1fr))"
			}
			if p.ColumnsMobile == "2" {
				colsMobile = "repeat(2, minmax(0, 1fr))"
			}
		}
		cardGap = strings.TrimSpace(p.CardGap)
		cardBg = strings.TrimSpace(p.CardBg)
		borderColor = strings.TrimSpace(p.BorderColor)
		cardRadius = strings.TrimSpace(p.CardRadius)
		hasCatFilter = p.ShowCategoryFilter
		hasDateBadge = p.ShowDateBadge
	}
	vars := map[string]string{
		"displayList": core.BoolVar(display == DisplayList),
		"lines":       strconv.Itoa(effectiveLines(p)),
		"imgRatio":    imageRatio(p),
		"colsTablet":  colsTablet,
		"colsMobile":  colsMobile,
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, articlelistCSS, vars); err != nil {
		core.ReportCSSCompileFailure("articlelist", err)
		return
	}
	// 样式解析器会校验未命中的条件段，普通图文卡无需解析整套皮肤和分页样式。
	skin := effectiveSkin(p)
	if skin != SkinDefault || display == DisplayPaged || cardGap != "" || cardBg != "" || borderColor != "" || cardRadius != "" || hasCatFilter || hasDateBadge {
		vars = map[string]string{
			"displayPaged":  core.BoolVar(display == DisplayPaged),
			"skinHover":     core.BoolVar(skin == SkinHover),
			"skinOverlay":   core.BoolVar(skin == SkinOverlay),
			"skinMinimal":   core.BoolVar(skin == SkinMinimal),
			"skinChess":     core.BoolVar(skin == SkinChess),
			"skinEditorial": core.BoolVar(skin == SkinEditorial),
			"cardGap":       cardGap,
			"cardBg":        cardBg,
			"borderColor":   borderColor,
			"cardRadius":    cardRadius,
			"hasCatFilter":  core.BoolVar(hasCatFilter),
			"hasDateBadge":  core.BoolVar(hasDateBadge),
		}
		if err := core.ApplyComponentCSSTmpl(b, sel, articleVariantsCSS, vars); err != nil {
			core.ReportCSSCompileFailure("articlelist", err)
			return
		}
	}
	if display != DisplayCarousel || p == nil {
		return
	}
	desktop, tablet, mobile, _ := resolvePerView(p)
	style, pos, arrowBg := arrowStyleOf(p.ArrowStyle), arrowPositionOf(p.ArrowPosition), p.ArrowBg
	vars = map[string]string{
		"trackHeight": "", "slideHeight": "auto",
		"pvDesktop": strconv.Itoa(desktop),
		"pvTablet":  strconv.Itoa(tablet),
		"pvMobile":  strconv.Itoa(mobile),
		"hasTablet": core.BoolVar(p.PerViewTablet > 0),
		"hasMobile": core.BoolVar(p.PerViewMobile > 0),
		"gap":       effectiveGap(p),

		"arrowSize":          strconv.Itoa(effectiveArrowSize(p)) + "px",
		"arrowBg":            arrowBg,
		"arrowBgTransparent": core.BoolVar(core.IsTransparentColor(arrowBg)),
		"arrowSquare":        core.BoolVar(style == ArrowSquare),
		"arrowGhost":         core.BoolVar(style == ArrowGhost),
		"arrowOutline":       core.BoolVar(style == ArrowOutline),
		"arrowOutside":       core.BoolVar(pos == ArrowOutside),

		// 圆点没有单独的配置项：固定 8px 与半透明白底，跟随主题令牌。
		"dotSize":        "8px",
		"dotGap":         "8px",
		"dotColor":       "",
		"dotActiveColor": "",
		"dotBar":         "",
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, articleCarouselCSS, vars); err != nil {
		core.ReportCSSCompileFailure("articlelist", err)
	}
}

//go:embed article_list.html
var articlelistTemplate string

// 卡片片段：网格 / 分页 / 轮播三路共用同一份 markup，避免三处维护四套皮肤。
//
//go:embed article_list_card.html
var articlelistCardTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"item": "sky-article-list-card", "image": "sky-article-list-media", "title": "sky-article-list-title", "text": "sky-article-list-excerpt", "button": "sky-article-list-link"})
	core.RegisterTemplate("article_list", articlelistTemplate)
	core.RegisterTemplate("article_list_card", articlelistCardTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initArticleListPager"},
		Feats:  []string{"data-sky-al-pager", "data-sky-al-filter"},
		Source: enhanceJS,
	})
}
