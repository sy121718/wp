package cardstack

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

//go:embed assets/enhance-hover.js
var enhanceHoverJS string

//go:embed assets/enhance-drag.js
var enhanceDragJS string

//go:embed assets/enhance-deck.js
var enhanceDeckJS string

//go:embed assets/enhance-slide.js
var enhanceSlideJS string

//go:embed cardstack.css
var cardstackCSS string

const Type = "core.cardstack"

const (
	TriggerHover  = "hover"
	TriggerScroll = "scroll"
	TriggerDrag   = "drag"

	TriggerDeck = "deck"

	TriggerSlide = "slide"
)

const (
	ShapeFan       = "fan"
	ShapeLine      = "line"
	ShapeBook      = "book"
	ShapeFlipbook  = "flipbook"
	ShapeFolder    = "folder"
	ShapeSleeve    = "sleeve"
	ShapeAccordion = "accordion"
	ShapeExpand    = "expand"
)

const (
	FlipStyleDefault      = "plain"
	FlipStyleSkeuomorphic = "skeuomorphic"
	FlipStyleMinimal      = "minimal"
)

const (
	defaultFlipAngle    = 42
	defaultFlipDecay    = 70
	defaultFlipDelay    = 28
	defaultFlipDuration = 520
)

const (
	directionVertical = "vertical"
)

const (
	defaultCount          = 9
	defaultHueStep        = 50
	defaultSpreadAngle    = 5
	defaultSpreadDistance = 120
	defaultScaleBase      = 94
	defaultScaleStep      = 2

	bookClosedDeg = 86

	cardLiftY = 50

	cardBorder = 10

	viewportGutter = 16

	dragPerspective = 1600.0

	dragGutter = 20

	contentPad = "24px"
)

const (
	widthNum       = "240px"
	heightNum      = "320px"
	widthContent   = "360px"
	heightContent  = "240px"
	widthScroll    = "720px"
	heightScroll   = "240px"
	defaultSpacing = "26vh"
	defaultSticky  = "50%"

	defaultCollectionLimit = 6

	defaultCardGap = "10px"

	defaultSlideHeight = "100dvh"

	defaultSlideCount = 3

	slideFitViewport = "viewport"

	slideDirectionHorizontal = "horizontal"

	deckClickNext = "next"

	dragModeCylinder = "cylinder"

	fallbackCardW = 320
	fallbackCardH = 240
)

const (
	colorPrimary = "var(--sky-c-primary, #2563eb)"
	colorSurface = "var(--sky-c-surface, #fff)"
)

type Props struct {
	Trigger string `json:"trigger,omitempty" ct:"select,hover=悬停展开,scroll=滚动堆叠,drag=拖拽旋转,deck=堆叠轮播,slide=全屏分页,default=hover,sec=content,label=触发方式" l10n:"-"`

	Shape string `json:"shape,omitempty" ct:"select,fan=扇形展开,line=直线排开,book=翻开的书,flipbook=叠页翻书,folder=档案袋抽拉,sleeve=卡套滑出,accordion=风琴折页,expand=弹性手风琴,default=fan,sec=content,label=展开形态,showif=trigger:hover" l10n:"-"`

	FlipStyle string `json:"flipStyle,omitempty" ct:"select,plain=普通,skeuomorphic=拟物,minimal=极简,default=plain,sec=style,label=叠页风格,showif=trigger:hover,showif=shape:flipbook" l10n:"-"`

	FlipAngle int `json:"flipAngle,omitempty" ct:"slider,min=10,max=75,step=1,sec=motion,label=首层翻角(deg),showif=trigger:hover,showif=shape:flipbook" l10n:"-"`

	FlipDecay int `json:"flipDecay,omitempty" ct:"slider,min=40,max=95,step=1,sec=motion,label=逐层衰减(%),showif=trigger:hover,showif=shape:flipbook" l10n:"-"`

	FlipDelay int `json:"flipDelay,omitempty" ct:"slider,min=0,max=80,step=2,sec=motion,label=逐层延迟(ms),showif=trigger:hover,showif=shape:flipbook|folder|sleeve|accordion" l10n:"-"`

	Direction string `json:"direction,omitempty" ct:"select,horizontal=横排一行,vertical=竖排一列,default=horizontal,sec=content,label=排开方向,showif=trigger:hover" l10n:"-"`

	Count int `json:"count,omitempty" ct:"slider,min=2,max=12,step=1,sec=content,label=占位卡数量"`

	Width string `json:"width,omitempty" ct:"dimension,maxlen=20,sec=content,label=卡片宽度" l10n:"-"`

	Height string `json:"height,omitempty" ct:"dimension,maxlen=20,sec=content,label=卡片高度" l10n:"-"`

	HueStep int `json:"hueStep,omitempty" ct:"slider,min=1,max=120,step=1,sec=style,label=色相步长(deg)"`

	SpreadAngle int `json:"spreadAngle,omitempty" ct:"slider,min=1,max=15,step=1,sec=motion,label=展开角度(deg),showif=trigger:hover"`

	SpreadDistance int `json:"spreadDistance,omitempty" ct:"slider,min=1,max=200,step=1,sec=motion,label=展开平移(px),showif=trigger:hover"`

	DeckDirection string `json:"deckDirection,omitempty" ct:"select,horizontal=横向切换,vertical=纵向切换,default=horizontal,sec=motion,label=切换方向,showif=trigger:deck" l10n:"-"`

	HoverEffect string `json:"hoverEffect,omitempty" ct:"select,=无,glow=发光,flash=闪烁,sec=motion,label=悬停效果,showif=trigger:hover|deck" l10n:"-"`

	DeckClick string `json:"deckClick,omitempty" ct:"select,zoom=展开放大,next=翻到下一页,default=zoom,sec=motion,label=点击卡片,showif=trigger:deck" l10n:"-"`

	DeckArrows bool `json:"deckArrows,omitempty" ct:"bool,sec=motion,label=翻页按钮,showif=trigger:deck"`

	DeckHighlight string `json:"deckHighlight,omitempty" ct:"select,=无,glow=发光,flash=闪烁,sec=motion,label=主卡高亮,showif=trigger:deck" l10n:"-"`

	DeckTransition string `json:"deckTransition,omitempty" ct:"select,=平滑,spring=回弹,ease-out=缓出,linear=线性,sec=motion,label=切换曲线,showif=trigger:deck" l10n:"-"`

	DeckDuration int `json:"deckDuration,omitempty" ct:"slider,min=200,max=900,step=10,sec=motion,label=切换时长(ms),showif=trigger:deck"`

	DeckOffset int `json:"deckOffset,omitempty" ct:"slider,min=5,max=120,step=1,sec=motion,label=相邻间距(%),showif=trigger:deck"`

	DeckRotate int `json:"deckRotate,omitempty" ct:"slider,min=0,max=20,step=1,sec=motion,label=相邻倾斜(deg),showif=trigger:deck"`

	DeckLoop bool `json:"deckLoop,omitempty" ct:"bool,sec=motion,label=循环切换,showif=trigger:deck"`

	DeckLayout string `json:"deckLayout,omitempty" ct:"select,=居中对称,stage=左退右叠,sec=motion,label=堆叠排布,showif=trigger:deck" l10n:"-"`

	DeckScaleStep int `json:"deckScaleStep,omitempty" ct:"slider,min=1,max=20,step=1,sec=motion,label=缩放递减(%),showif=trigger:deck"`

	DragMode string `json:"dragMode,omitempty" ct:"select,ring=平面圆环,cylinder=三维环绕,default=ring,sec=motion,label=排布方式,showif=trigger:drag" l10n:"-"`

	DragRadius int `json:"dragRadius,omitempty" ct:"slider,min=0,max=1200,step=10,sec=motion,label=环形半径(0=自动),showif=trigger:drag"`

	SlideFit string `json:"slideFit,omitempty" ct:"select,=页面内滚动区,viewport=铺满视口(整页分页),sec=layout,label=贴合方式,showif=trigger:slide" l10n:"-"`

	SlideDirection string `json:"slideDirection,omitempty" ct:"select,vertical=纵向滚动,horizontal=横向滚动,default=vertical,sec=layout,label=滚动方向,showif=trigger:slide" l10n:"-"`

	SlideEffect string `json:"slideEffect,omitempty" ct:"select,=无（纯覆盖）,fade=淡入,zoom=缩放入场,flip=翻转入场,bounce=弹入,back=回弹入场,rotate=旋转入场,light=光速入场,roll=滚入,jack=弹出,sec=motion,label=切换动画,showif=trigger:slide" l10n:"-"`

	SlideHighlight string `json:"slideHighlight,omitempty" ct:"select,=无,glow=发光,flash=闪烁,sec=motion,label=当前屏高亮,showif=trigger:slide" l10n:"-"`

	SlideStack bool `json:"slideStack,omitempty" ct:"bool,sec=layout,label=堆叠翻页,showif=trigger:slide"`

	SlideHeight string `json:"slideHeight,omitempty" ct:"dimension,maxlen=20,sec=layout,label=每屏高度,showif=trigger:slide" l10n:"-"`

	Spacing string `json:"spacing,omitempty" ct:"dimension,maxlen=20,sec=layout,label=卡片间距,showif=trigger:scroll" l10n:"-"`

	StickyTop string `json:"stickyTop,omitempty" ct:"dimension,maxlen=20,sec=layout,label=粘住位置,showif=trigger:scroll" l10n:"-"`

	ScaleBase int `json:"scaleBase,omitempty" ct:"slider,min=50,max=100,step=1,sec=motion,label=基准缩放(%),showif=trigger:scroll"`

	ScaleStep int `json:"scaleStep,omitempty" ct:"slider,min=1,max=10,step=1,sec=motion,label=缩放增量(%),showif=trigger:scroll"`

	CollectionSource string `json:"collectionSource,omitempty" ct:"select,=不使用,content:article=文章列表,content:product=商品列表,content:article_category=分类列表,sec=collection,label=内容集合" l10n:"-"`

	CollectionLimit int `json:"collectionLimit,omitempty" ct:"slider,min=1,max=24,step=1,sec=collection,label=取几条,showif=collectionSource:content:article|content:product|content:article_category"`

	CollectionEmpty string `json:"collectionEmpty,omitempty" ct:"select,=显示占位文案,hide=隐藏整个组件,sec=collection,label=无内容时,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CollectionEmptyText string `json:"collectionEmptyText,omitempty" ct:"text,maxlen=60,sec=collection,label=占位文案,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardLinkText string `json:"cardLinkText,omitempty" ct:"text,maxlen=30,sec=collection,label=链接文案,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	ListPageLink string `json:"listPageLink,omitempty" ct:"text,maxlen=30,sec=collection,label=列表页链接文案,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardImageField string `json:"cardImageField,omitempty" ct:"collectionfield,maxlen=40,sec=collection,label=图片字段,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardTitleField string `json:"cardTitleField,omitempty" ct:"collectionfield,maxlen=40,sec=collection,label=标题字段,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardTextField string `json:"cardTextField,omitempty" ct:"collectionfield,maxlen=40,sec=collection,label=正文字段,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardMetaField string `json:"cardMetaField,omitempty" ct:"collectionfield,maxlen=40,sec=collection,label=附注字段,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardLinkField string `json:"cardLinkField,omitempty" ct:"collectionfield,maxlen=40,sec=collection,label=链接字段,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardLinkPrefix string `json:"cardLinkPrefix,omitempty" ct:"text,maxlen=80,sec=collection,label=链接前缀,showif=collectionSource:content:article|content:product|content:article_category" l10n:"-"`

	CardLayout string `json:"cardLayout,omitempty" ct:"select,column=纵向排列,row=横向排列,default=column,sec=style,label=卡内排列" l10n:"-"`

	CardGap string `json:"cardGap,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡内间距" l10n:"-"`

	CardJustify string `json:"cardJustify,omitempty" ct:"select,=居中,flex-start=靠前,center=居中,flex-end=靠后,space-between=两端对齐,sec=style,label=主轴对齐" l10n:"-"`

	CardAlign string `json:"cardAlign,omitempty" ct:"select,=居中,flex-start=靠前,center=居中,flex-end=靠后,stretch=拉伸,sec=style,label=交叉轴对齐" l10n:"-"`

	CardBackground string `json:"cardBackground,omitempty" ct:"color,maxlen=200,sec=style,label=卡片背景" l10n:"-"`

	CardPadding string `json:"cardPadding,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片内边距" l10n:"-"`

	CardRadius string `json:"cardRadius,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片圆角" l10n:"-"`

	CardBorder string `json:"cardBorder,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片边框宽度" l10n:"-"`

	Zoom string `json:"zoom,omitempty" ct:"select,on=开启,off=关闭,default=on,sec=content,label=点击放大" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

type Component struct{}

func (*Component) Actions() []core.ActionSpec {
	return []core.ActionSpec{{Key: "list", AllowedKinds: []core.ActionKind{core.ActionPage, core.ActionPresentation, core.ActionExternal}}}
}
func (*Component) RequiredActions() []string { return nil }

func (c *Component) CollectionProp() string { return "collectionSource" }

func init() {
	core.Register(&Component{}, nodeViewOf)
	core.RegisterTemplate("cardstack", cardstackTemplate)

	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initCardStackHover"},
		Feats:         []string{"data-cardstack-hover"},
		Source:        enhanceHoverJS,
		DeferViewport: true,
	})

	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initCardStacks"},
		Feats:         []string{"data-cardstack-drag"},
		Source:        enhanceDragJS,
		DeferViewport: true,
	})

	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initCardDecks"},
		Feats:         []string{"data-cardstack-deck"},
		Source:        enhanceDeckJS,
		DeferViewport: true,
	})

	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initSlideStacks"},
		Feats:         []string{"data-cardstack-slide"},
		Source:        enhanceSlideJS,
		DeferViewport: true,
	})
}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"trigger":        "hover",
			"shape":          "fan",
			"count":          9,
			"hueStep":        50,
			"spreadAngle":    5,
			"spreadDistance": 120,
		},
		DisplayName: "卡片堆叠",
		Hint:        "悬停扇形/直排 · 滚动堆叠",
	}
}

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
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	for _, f := range []struct{ key, val string }{
		{"卡片宽度", p.Width},
		{"卡片高度", p.Height},
		{"卡片间距", p.Spacing},
		{"粘住位置", p.StickyTop},
		{"卡片背景", p.CardBackground},
		{"卡片内边距", p.CardPadding},
		{"卡片圆角", p.CardRadius},
		{"卡片边框宽度", p.CardBorder},
		{"卡内间距", p.CardGap},
	} {
		if f.val != "" && !core.IsSafeCSSValue(f.val) {
			return fmt.Errorf("节点 %s: 无效的%s: %q", node.ID, f.key, f.val)
		}
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		return core.ValidateAdvanced(adv, node.ID, ids)
	}
	return nil
}

func effectiveTrigger(p *Props) string {
	switch p.Trigger {
	case TriggerScroll:
		return TriggerScroll
	case TriggerDrag:
		return TriggerDrag
	case TriggerDeck:
		return TriggerDeck
	case TriggerSlide:
		return TriggerSlide
	}
	return TriggerHover
}

func effectiveShape(p *Props) string {
	switch p.Shape {
	case ShapeLine, ShapeBook, ShapeFlipbook, ShapeFolder, ShapeSleeve, ShapeAccordion, ShapeExpand:
		return p.Shape
	}
	return ShapeFan
}

func isTactileShape(shape string) bool {
	switch shape {
	case ShapeFlipbook, ShapeFolder, ShapeSleeve, ShapeAccordion, ShapeExpand:
		return true
	}
	return false
}

func effectiveFlipStyle(p *Props) string {
	switch p.FlipStyle {
	case FlipStyleSkeuomorphic:
		return FlipStyleSkeuomorphic
	case FlipStyleMinimal:
		return FlipStyleMinimal
	}
	return FlipStyleDefault
}

func effectiveFlipAngle(p *Props) float64 {
	if p.FlipAngle <= 0 {
		return defaultFlipAngle
	}
	if p.FlipAngle > 75 {
		return 75
	}
	return float64(p.FlipAngle)
}

func effectiveFlipDecay(p *Props) float64 {
	if p.FlipDecay <= 0 {
		return float64(defaultFlipDecay) / 100
	}
	if p.FlipDecay < 40 {
		return 0.40
	}
	if p.FlipDecay > 95 {
		return 0.95
	}
	return float64(p.FlipDecay) / 100
}

func effectiveFlipDelay(p *Props) int {
	if p.FlipDelay < 0 {
		return 0
	}
	if p.FlipDelay == 0 {
		return defaultFlipDelay
	}
	if p.FlipDelay > 80 {
		return 80
	}
	return p.FlipDelay
}

func collectionSource(p *Props) string { return strings.TrimSpace(p.CollectionSource) }

const (
	collectionSourceArticle = "content:article"
	collectionSourceProduct = "content:product"

	defaultArticleMoreText = "更多文章"
	defaultProductMoreText = "全部商品"
)

func collectionListPageLink(node *core.Node, source string, p *Props, ctx *core.RenderContext) (action core.ResolvedAction, text string, err error) {
	if _, configured := node.Actions["list"]; !configured {
		return action, "", nil
	}
	action, err = ctx.ResolveAction(node, "list")
	if err != nil {
		return action, "", err
	}
	text = "查看全部"
	switch source {
	case collectionSourceArticle:
		text = defaultArticleMoreText
	case collectionSourceProduct:
		text = defaultProductMoreText
	}
	if p != nil && strings.TrimSpace(p.ListPageLink) != "" {
		text = strings.TrimSpace(p.ListPageLink)
	}
	return action, text, nil
}

func effectiveCollectionLimit(p *Props) int {
	if p.CollectionLimit <= 0 {
		return defaultCollectionLimit
	}
	return p.CollectionLimit
}

const (
	defaultDeckOffset    = 54
	defaultDeckRotate    = 4
	defaultDeckScaleStep = 6

	defaultDeckOffsetVertical = 12
)

func effectiveDeckDirection(p *Props) string {
	if p.DeckDirection == "vertical" {
		return "vertical"
	}
	return "horizontal"
}

func effectiveDeckOffset(p *Props) int {
	if p.DeckOffset <= 0 {
		return defaultDeckOffset
	}
	return p.DeckOffset
}

func effectiveDeckRotate(p *Props) int {
	if p.DeckRotate <= 0 {
		return defaultDeckRotate
	}
	return p.DeckRotate
}

func effectiveDeckScaleStep(p *Props) int {
	if p.DeckScaleStep <= 0 {
		return defaultDeckScaleStep
	}
	return p.DeckScaleStep
}

func effectiveDirection(p *Props) string {
	if p.Direction == "vertical" {
		return "vertical"
	}
	return "horizontal"
}

func effectiveCount(p *Props) int {
	if p.Count < 2 {
		if effectiveTrigger(p) == TriggerSlide {
			return defaultSlideCount
		}
		return defaultCount
	}
	return p.Count
}

func effectiveHueStep(p *Props) int {
	if p.HueStep <= 0 {
		return defaultHueStep
	}
	return p.HueStep
}

func effectiveSpreadAngle(p *Props) int {
	if p.SpreadAngle <= 0 {
		return defaultSpreadAngle
	}
	return p.SpreadAngle
}

func effectiveSpreadDistance(p *Props) int {
	if p.SpreadDistance <= 0 {
		return defaultSpreadDistance
	}
	return p.SpreadDistance
}

func effectiveSpacing(p *Props) string {
	if p.Spacing == "" {
		return defaultSpacing
	}
	return p.Spacing
}

func effectiveStickyTop(p *Props) string {
	if p.StickyTop == "" {
		return defaultSticky
	}
	return p.StickyTop
}

func effectiveScaleBase(p *Props) int {
	if p.ScaleBase <= 0 {
		return defaultScaleBase
	}
	return p.ScaleBase
}

func effectiveScaleStep(p *Props) int {
	if p.ScaleStep <= 0 {
		return defaultScaleStep
	}
	return p.ScaleStep
}

func zoomEnabled(p *Props) bool {
	if effectiveTrigger(p) == TriggerSlide {
		return false
	}
	if effectiveTrigger(p) == TriggerDeck && p.DeckClick == deckClickNext {
		return false
	}
	return p.Zoom != "off"
}

func hasContent(node *core.Node) bool { return node != nil && len(node.Children) > 0 }

func cardCount(node *core.Node, p *Props) int {
	if hasContent(node) {
		return len(node.Children)
	}
	return effectiveCount(p)
}

func cardSize(p *Props, trigger string, content bool) (width, height string) {
	width, height = p.Width, p.Height
	defW, defH := widthNum, heightNum
	switch {
	case trigger == TriggerScroll:
		defW, defH = widthScroll, heightScroll
	case trigger == TriggerSlide:

		defW, defH = "100%", widthContent
	case content:
		defW, defH = widthContent, heightContent
	}
	if width == "" {
		width = defW
	}
	if height == "" {
		height = defH
	}
	return width, height
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func fnum(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

func scaleOf(i, base, step int) float64 { return float64(base+i*step) / 100 }

func keyframesName(id string, i int) string { return "sky-cs-" + id + "-" + strconv.Itoa(i+1) }

func CompileCSS(node *core.Node, p *Props, cardN int, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(node.ID)
	trigger := effectiveTrigger(p)

	content := hasContent(node) || collectionSource(p) != ""
	n := cardN
	if n <= 0 {
		n = cardCount(node, p)
	}
	width, height := cardSize(p, trigger, content)

	vars := cardstackVars(p, trigger, content, width, height)
	cardStyleVars(p, vars)
	hoverCSSVars(p, n, width, height, vars)
	scrollCSSVars(p, vars)
	dragCSSVars(p, n, width, height, vars)
	deckCSSVars(p, n, width, height, vars)
	slideCSSVars(p, vars)

	lists := map[string][]map[string]string{
		"hoverCards":     hoverCards(p, n, width),
		"flipCards":      flipCards(p, n),
		"folderCards":    folderCards(p, n),
		"sleeveCards":    sleeveCards(p, n),
		"accordionCards": accordionCards(p, n),
		"expandCards":    expandCards(p, n),
		"scrollCards":    scrollCards(node.ID, p, n),
		"dragCards":      dragCards(p, n, width, height),
		"deckCards":      deckCards(p, n, width, height),
		"slideCards":     slideCards(n),
	}

	switch trigger {
	case TriggerDeck:
		needKeyframe(b, loopEffectKey(p.DeckHighlight))
	case TriggerSlide:
		needKeyframe(b, slideEffectKeyframe(p))
		needKeyframe(b, loopEffectKey(p.SlideHighlight))
	case TriggerHover:
		needKeyframe(b, loopEffectKey(p.HoverEffect))
	}

	if err := core.ApplyComponentCSSTmplLists(b, sel, cardstackCSS, vars, lists); err != nil {
		core.ReportCSSCompileFailure("cardstack", err)
	}
}

func needKeyframe(b *core.CSSBuckets, name string) {
	if name != "" {
		b.NeedKeyframes(name)
	}
}

func cardstackVars(p *Props, trigger string, content bool, width, height string) map[string]string {
	return map[string]string{
		"triggerHover":  core.BoolVar(trigger == TriggerHover),
		"triggerScroll": core.BoolVar(trigger == TriggerScroll),
		"notScroll":     core.BoolVar(trigger != TriggerScroll),
		"triggerDrag":   core.BoolVar(trigger == TriggerDrag),
		"triggerDeck":   core.BoolVar(trigger == TriggerDeck),
		"triggerSlide":  core.BoolVar(trigger == TriggerSlide),
		"content":       core.BoolVar(content),
		"solid":         core.BoolVar(!content),
		"zoom":          core.BoolVar(zoomEnabled(p)),
		"collection":    core.BoolVar(collectionSource(p) != ""),
		"focusRing":     core.BoolVar(trigger == TriggerDrag || trigger == TriggerDeck),
		"width":         width,
		"height":        height,

		"cardBorderX2": strconv.Itoa(2 * cardBorder),
	}
}

func cardStyleVars(p *Props, vars map[string]string) {
	padding := p.CardPadding
	if padding == "" {
		padding = contentPad
	}
	radius := p.CardRadius
	if radius == "" {
		radius = "16px"
	}
	border := p.CardBorder
	if border == "" {
		border = strconv.Itoa(cardBorder) + "px"
	}
	background := p.CardBackground
	if background == "" {
		background = colorSurface
	}
	gap := p.CardGap
	if gap == "" {
		gap = defaultCardGap
	}

	vars["cardLayoutContent"] = pickEnum(p.CardLayout, "column", "column", "row")
	vars["cardJustifyContent"] = pickEnum(p.CardJustify, "center", "flex-start", "center", "flex-end", "space-between")
	vars["cardAlignContent"] = pickEnum(p.CardAlign, "center", "flex-start", "center", "flex-end", "stretch")
	vars["cardGapContent"] = gap
	vars["cardPaddingContent"] = padding
	vars["cardBackgroundContent"] = background
	vars["cardBorderContent"] = border
	vars["cardRadiusContent"] = radius

	solidRadius := p.CardRadius
	if solidRadius == "" {
		solidRadius = "8px"
	}
	solidBorder := p.CardBorder
	if solidBorder == "" {
		solidBorder = strconv.Itoa(cardBorder) + "px"
	}
	solidBackground := p.CardBackground
	if solidBackground == "" {
		solidBackground = colorPrimary
	}
	vars["cardRadiusSolid"] = solidRadius
	vars["cardBorderSolid"] = solidBorder
	vars["cardBackgroundSolid"] = solidBackground
}

func hoverCSSVars(p *Props, n int, width, height string, vars map[string]string) {
	dist := float64(effectiveSpreadDistance(p))
	mid := float64(n-1) / 2.0
	shape := effectiveShape(p)
	fan := shape == ShapeFan
	isFlip := shape == ShapeFlipbook
	isFolder := shape == ShapeFolder
	isSleeve := shape == ShapeSleeve
	isAccordion := shape == ShapeAccordion
	isExpand := shape == ShapeExpand
	isTactile := isTactileShape(shape)
	vertical := !fan && !isTactile && effectiveDirection(p) == directionVertical
	trackHeight := fmt.Sprintf("min-height: calc(%s + %dpx)", height, 2*cardLiftY)
	wrapPadding := "padding: 40px 0"
	switch {
	case isFlip:
		trackHeight = fmt.Sprintf("min-height: calc(%s + 24px)", height)
		wrapPadding = "padding: 40px 24px"
	case isFolder:
		trackHeight = fmt.Sprintf("min-height: calc(%s + 24px)", height)
		wrapPadding = fmt.Sprintf("padding: %dpx 24px 32px", 48+n*16)
	case isSleeve:
		trackHeight = fmt.Sprintf("min-height: calc(%s + 24px)", height)
		wrapPadding = "padding: 40px 24px"
	case isAccordion:
		trackHeight = fmt.Sprintf("min-height: %s", height)
		wrapPadding = "padding: 36px 16px"
	case isExpand:
		trackHeight = fmt.Sprintf("min-height: %s", height)
		wrapPadding = "padding: 20px 0"
	case vertical:
		trackHeight = fmt.Sprintf("min-height: calc(%s + %dpx)", height, int(2*mid*dist))
	case fan:
		maxRad := mid * float64(effectiveSpreadAngle(p)) * math.Pi / 180
		cardW := cssPx(width, fallbackCardW)
		cardH := cssPx(height, fallbackCardH)
		halfH := cardH / 2
		rotHalfH := halfH*math.Cos(maxRad) + (cardW/2)*math.Sin(maxRad)
		upNeed := math.Max(float64(cardLiftY)+halfH, float64(cardLiftY)*math.Cos(maxRad)+rotHalfH)
		downNeed := mid*dist*math.Sin(maxRad) - float64(cardLiftY)*math.Cos(maxRad) + rotHalfH
		baseHalf := halfH + float64(cardLiftY)
		padTop := int(math.Max(40, math.Ceil(upNeed-baseHalf)+24))
		padBottom := int(math.Max(32, math.Ceil(downNeed-baseHalf)+24))
		wrapPadding = fmt.Sprintf("padding: %dpx 0 %dpx", padTop, padBottom)
	default:
		trackHeight = "min-height: " + height
	}
	style := effectiveFlipStyle(p)
	vars["hoverTrackHeight"] = trackHeight
	vars["hoverWrapPadding"] = wrapPadding
	vars["book"] = core.BoolVar(shape == ShapeBook)
	vars["flipbook"] = core.BoolVar(isFlip)
	vars["folder"] = core.BoolVar(isFolder)
	vars["sleeve"] = core.BoolVar(isSleeve)
	vars["accordion"] = core.BoolVar(isAccordion)
	vars["expand"] = core.BoolVar(isExpand)
	vars["standardHover"] = core.BoolVar(!isTactile)
	vars["tactileStack"] = core.BoolVar(isFlip || isFolder || isSleeve)
	vars["flipStyleDefault"] = core.BoolVar(style == FlipStyleDefault)
	vars["flipStyleSkeu"] = core.BoolVar(style == FlipStyleSkeuomorphic)
	vars["flipStyleMinimal"] = core.BoolVar(style == FlipStyleMinimal)
	vars["flipDuration"] = strconv.Itoa(defaultFlipDuration) + "ms"
	vars["springSoft"] = core.SpringSoftCurve
	kf := loopEffectKey(p.HoverEffect)
	vars["hoverEffect"] = core.BoolVar(kf != "")
	vars["hoverEffectKey"] = kf
}

func folderCards(p *Props, n int) []map[string]string {
	if effectiveTrigger(p) != TriggerHover || effectiveShape(p) != ShapeFolder || n <= 0 {
		return nil
	}
	delay := effectiveFlipDelay(p)
	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		restTransform := "rotateX(0deg)"
		openTransform := "rotateX(-22deg)"
		if i > 0 {
			restY := -4 * i
			restScale := math.Max(0.84, 1-0.03*float64(i))
			restTransform = fmt.Sprintf("translateY(%dpx) scale(%.2f)", restY, restScale)
			sign := 1.0
			if i%2 == 0 {
				sign = -1.0
			}
			openY := -(18 + 26*i)
			openX := sign * float64(12+6*(i-1))
			openRot := sign * float64(2+i)
			openScale := math.Max(0.88, 1-0.015*float64(i))
			openTransform = fmt.Sprintf("translate3d(%.0fpx, %dpx, %dpx) rotate(%.1fdeg) scale(%.2f)", openX, openY, -i*4, openRot, openScale)
		}
		lum := 100 - i*3
		if lum < 86 {
			lum = 86
		}
		cards = append(cards, map[string]string{
			"nth":           strconv.Itoa(i + 1),
			"z":             strconv.Itoa(n - i),
			"restTransform": restTransform,
			"openTransform": openTransform,
			"openDelay":     strconv.Itoa(delay*i) + "ms",
			"closeDelay":    strconv.Itoa(delay*(n-1-i)) + "ms",
			"cardBg":        fmt.Sprintf("hsl(36, 20%%, %d%%)", lum),
		})
	}
	return cards
}

func sleeveCards(p *Props, n int) []map[string]string {
	if effectiveTrigger(p) != TriggerHover || effectiveShape(p) != ShapeSleeve || n <= 0 {
		return nil
	}
	delay := effectiveFlipDelay(p)
	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		restX := 6 * i
		openX := -12
		openY := 0
		openRot := 0.0
		if i > 0 {
			openX = 32 + 46*i
			openY = -8 * i
			openRot = 1.6 * float64(i)
		}
		lum := 98 - i*3
		if lum < 84 {
			lum = 84
		}
		cards = append(cards, map[string]string{
			"nth":        strconv.Itoa(i + 1),
			"z":          strconv.Itoa(n - i),
			"restX":      strconv.Itoa(restX) + "px",
			"openX":      strconv.Itoa(openX) + "px",
			"openY":      strconv.Itoa(openY) + "px",
			"openRot":    strconv.FormatFloat(openRot, 'f', 1, 64) + "deg",
			"openDelay":  strconv.Itoa(delay*i) + "ms",
			"closeDelay": strconv.Itoa(delay*(n-1-i)) + "ms",
			"cardBg":     fmt.Sprintf("hsl(220, 14%%, %d%%)", lum),
		})
	}
	return cards
}

func accordionCards(p *Props, n int) []map[string]string {
	if effectiveTrigger(p) != TriggerHover || effectiveShape(p) != ShapeAccordion || n <= 0 {
		return nil
	}
	delay := effectiveFlipDelay(p)
	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		origin := "left center"
		foldDeg := 26
		shade := "rgba(255,255,255,.16)"
		if i%2 == 1 {
			origin = "right center"
			foldDeg = -26
			shade = "rgba(15,23,42,.10)"
		}
		lum := 98 - (i%2)*4
		cards = append(cards, map[string]string{
			"nth":        strconv.Itoa(i + 1),
			"origin":     origin,
			"foldDeg":    strconv.Itoa(foldDeg) + "deg",
			"shade":      shade,
			"openDelay":  strconv.Itoa(delay*i) + "ms",
			"closeDelay": strconv.Itoa(delay*(n-1-i)) + "ms",
			"cardBg":     fmt.Sprintf("hsl(40, 14%%, %d%%)", lum),
		})
	}
	return cards
}

func expandCards(p *Props, n int) []map[string]string {
	if effectiveTrigger(p) != TriggerHover || effectiveShape(p) != ShapeExpand || n <= 0 {
		return nil
	}
	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		lum := 94 - (i%4)*5
		cards = append(cards, map[string]string{
			"nth":    strconv.Itoa(i + 1),
			"cardBg": fmt.Sprintf("hsl(%d, 22%%, %d%%)", 210+(i*32)%120, lum),
		})
	}
	return cards
}

func flipCards(p *Props, n int) []map[string]string {
	if effectiveTrigger(p) != TriggerHover || effectiveShape(p) != ShapeFlipbook || n <= 0 {
		return nil
	}
	baseAngle := effectiveFlipAngle(p)
	decay := effectiveFlipDecay(p)
	delay := effectiveFlipDelay(p)
	style := effectiveFlipStyle(p)

	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		ratio := math.Pow(decay, float64(i))
		deg := baseAngle * ratio
		openDelay := delay * i
		closeDelay := delay * (n - 1 - i)
		restZ := -i * 2
		touchDeg := deg * 0.65

		restShadow, openShadow, sheenOpen, cardBg, cardBorder := flipLayerStyle(style, i, n, ratio)

		cards = append(cards, map[string]string{
			"nth":        strconv.Itoa(i + 1),
			"z":          strconv.Itoa(n - i),
			"deg":        strconv.FormatFloat(deg, 'f', 2, 64),
			"touchDeg":   strconv.FormatFloat(touchDeg, 'f', 2, 64),
			"restZ":      strconv.Itoa(restZ),
			"openDelay":  strconv.Itoa(openDelay) + "ms",
			"closeDelay": strconv.Itoa(closeDelay) + "ms",
			"restShadow": restShadow,
			"openShadow": openShadow,
			"sheenOpen":  sheenOpen,
			"cardBg":     cardBg,
			"cardBorder": cardBorder,
		})
	}
	return cards
}

func flipLayerStyle(style string, i, n int, ratio float64) (restShadow, openShadow, sheenOpen, cardBg, cardBorder string) {
	castX := int(math.Round(10 + 18*ratio))
	castY := int(math.Round(12 + 16*ratio))
	castBlur := int(math.Round(20 + 26*ratio))
	castSpread := int(math.Round(-8 - 4*ratio))

	switch style {
	case FlipStyleSkeuomorphic:
		restAlpha := 0.14 + 0.04*float64(i)/math.Max(1, float64(n-1))
		openAlpha := 0.14 + 0.16*ratio
		restShadow = fmt.Sprintf("inset 0 1px 0 rgba(255,255,255,.9), inset 0 -1px 0 rgba(15,23,42,.08), 0 %dpx %dpx -10px rgba(15,23,42,%.2f), 0 2px 6px rgba(15,23,42,.08)",
			8+i*2, 18+i*3, restAlpha)
		openShadow = fmt.Sprintf("inset 0 1px 0 rgba(255,255,255,.92), inset -1px 0 0 rgba(15,23,42,.06), %dpx %dpx %dpx %dpx rgba(15,23,42,%.2f), 4px 6px 14px rgba(15,23,42,.10)",
			castX+2, castY+2, castBlur+6, castSpread, openAlpha)
		sheenOpen = fmt.Sprintf("%.2f", 0.55+0.35*ratio)
		lum := 98 - i*3
		if lum < 84 {
			lum = 84
		}
		cardBg = fmt.Sprintf("hsl(38, 22%%, %d%%)", lum)
		cardBorder = "1px solid rgba(15,23,42,.12)"
	case FlipStyleMinimal:
		openAlpha := 0.06 + 0.10*ratio
		restShadow = fmt.Sprintf("0 %dpx %dpx -8px rgba(15,23,42,.08), 0 1px 2px rgba(15,23,42,.04)", 4+i, 12+i*2)
		openShadow = fmt.Sprintf("%dpx %dpx %dpx %dpx rgba(15,23,42,%.2f), 2px 3px 8px rgba(15,23,42,.05)",
			castX-2, castY-2, castBlur-2, castSpread, openAlpha)
		sheenOpen = fmt.Sprintf("%.2f", 0.25+0.35*ratio)
		lum := 99 - i*2
		if lum < 90 {
			lum = 90
		}
		cardBg = fmt.Sprintf("hsl(40, 12%%, %d%%)", lum)
		cardBorder = "1px solid rgba(15,23,42,.08)"
	default:
		openAlpha := 0.10 + 0.13*ratio
		restShadow = fmt.Sprintf("0 %dpx %dpx -10px rgba(15,23,42,.12), 0 2px 5px rgba(15,23,42,.05)", 8+i, 20+i*2)
		openShadow = fmt.Sprintf("%dpx %dpx %dpx %dpx rgba(15,23,42,%.2f), 3px 5px 12px rgba(15,23,42,.07)",
			castX, castY, castBlur, castSpread, openAlpha)
		sheenOpen = fmt.Sprintf("%.2f", 0.35+0.40*ratio)
		lum := 100 - i*2
		if lum < 88 {
			lum = 88
		}
		cardBg = fmt.Sprintf("hsl(220, 14%%, %d%%)", lum)
		cardBorder = "1px solid rgba(15,23,42,.10)"
	}
	return restShadow, openShadow, sheenOpen, cardBg, cardBorder
}

func hoverCards(p *Props, n int, width string) []map[string]string {
	if isTactileShape(effectiveShape(p)) {
		return nil
	}
	mid := float64(n-1) / 2.0
	hueStep := float64(effectiveHueStep(p))
	angle := float64(effectiveSpreadAngle(p))
	dist := float64(effectiveSpreadDistance(p))
	fan := effectiveShape(p) == ShapeFan
	book := effectiveShape(p) == ShapeBook
	vertical := !fan && effectiveDirection(p) == directionVertical

	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		offset := float64(i) - mid
		item := map[string]string{
			"nth": strconv.Itoa(i + 1),

			"hue": fmt.Sprintf("%.0f", offset*hueStep),

			"origin":    "left center",
			"closedDeg": num(float64(bookClosedDeg)),
		}
		if offset < 0 {
			item["origin"] = "right center"
			item["closedDeg"] = num(-float64(bookClosedDeg))
		}

		var fixed, adaptive string
		switch {
		case book:

			openX := offset * cssPx(width, fallbackCardW) * 0.58

			allow := fmt.Sprintf("calc((50vw - %dpx - 50%%) / %s)", viewportGutter, fnum(mid))
			openXDecl := fmt.Sprintf("clamp(calc(-1 * %s), %spx, %s)", allow, num(openX), allow)
			fixed = "rotateY(0deg) translateX(" + openXDecl + ")"
			adaptive = fixed
		case fan:

			rad := math.Abs(offset*angle) * math.Pi / 180
			cosT, sinT := math.Cos(rad), math.Sin(rad)
			allow := fmt.Sprintf("calc((50vw - %dpx - %spx - %s * 50%% - %s * var(--sky-cardstack-h) / 2) / %s)",
				viewportGutter, fnum(cardLiftY*sinT), fnum(cosT), fnum(sinT), fnum(cosT*mid))
			fixed = fmt.Sprintf("rotate(%sdeg) translate(%spx, -%dpx)", num(offset*angle), num(offset*dist), cardLiftY)
			adaptive = fmt.Sprintf("rotate(%sdeg) translate(calc(%s * clamp(0px, %s, %dpx)), -%dpx)",
				num(offset*angle), num(offset), allow, int(dist), cardLiftY)
		case vertical:

			allow := fmt.Sprintf("calc((50vh - %dpx - var(--sky-cardstack-h) / 2) / %s)", viewportGutter, num(mid))
			fixed = fmt.Sprintf("translate(0px, %spx)", num(offset*dist))
			adaptive = fmt.Sprintf("translate(0px, calc(%s * clamp(0px, %s, %dpx)))",
				num(offset), allow, int(dist))
		default:

			allow := fmt.Sprintf("calc((50vw - %dpx - 50%%) / %s)", viewportGutter, num(mid))
			fixed = fmt.Sprintf("translate(%spx, 0px)", num(offset*dist))
			adaptive = fmt.Sprintf("translate(calc(%s * clamp(0px, %s, %dpx)), 0px)",
				num(offset), allow, int(dist))
		}

		item["fixed"] = fixed
		item["adaptive"] = adaptive
		cards = append(cards, item)
	}
	return cards
}

func scrollCSSVars(p *Props, vars map[string]string) {
	vars["spacing"] = effectiveSpacing(p)
	vars["stickyTop"] = effectiveStickyTop(p)
}

func scrollCards(id string, p *Props, n int) []map[string]string {
	base, step := effectiveScaleBase(p), effectiveScaleStep(p)
	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		s := scaleOf(i, base, step)
		cards = append(cards, map[string]string{
			"nth":       strconv.Itoa(i + 1),
			"scale":     fnum(s),
			"scaleFrom": fnum(s * 1.12),
			"kf":        keyframesName(id, i),
		})
	}
	return cards
}

func dragCSSVars(p *Props, n int, width, height string, vars map[string]string) {
	radius := dragRadius(p, n, width, height)
	cardH := cssPx(height, fallbackCardH)
	cylinder := p.DragMode == dragModeCylinder
	occupancy := width
	if cylinder && radius > 0 && radius < dragPerspective {
		occupancy = fmt.Sprintf("calc(%s * %.4f)", width, dragPerspective/(dragPerspective-radius))
	}

	vars["dragTrackMinHeight"] = fmt.Sprintf("min-height: %dpx", int(2*radius+cardH))
	vars["dragSideRoom"] = fmt.Sprintf("max(0px, calc((100vw - %s) / 2 - %dpx))", occupancy, dragGutter)
	vars["dragCylinder"] = core.BoolVar(cylinder)
	vars["dragPerspective"] = strconv.Itoa(int(dragPerspective))
	vars["deckArrows"] = core.BoolVar(p.DeckArrows)
}

func dragCards(p *Props, n int, width, height string) []map[string]string {
	radius := dragRadius(p, n, width, height)
	cylinder := p.DragMode == dragModeCylinder
	hueStep := float64(effectiveHueStep(p))
	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		angle := 360 * float64(i) / float64(n)
		cards = append(cards, map[string]string{
			"nth":       strconv.Itoa(i + 1),
			"transform": dragCardTransform(angle, radius, cylinder),

			"hue": fmt.Sprintf("%.0f", float64(i)*hueStep),
		})
	}
	return cards
}

func slideEffectKeyframe(p *Props) string {
	horizontal := p.SlideDirection == slideDirectionHorizontal

	name := ""
	switch p.SlideEffect {
	case "fade":
		if horizontal {
			name = "fade-in-bottom-right"
		} else {
			name = "fade-in-bottom-left"
		}
	case "zoom":
		if horizontal {
			name = "zoom-in-right"
		} else {
			name = "zoom-in-up"
		}
	case "flip":
		if horizontal {
			name = "flip-in-y"
		} else {
			name = "flip-in-x"
		}
	case "bounce":
		if horizontal {
			name = "bounce-in-right"
		} else {
			name = "bounce-in-up"
		}
	case "back":
		if horizontal {
			name = "back-in-right"
		} else {
			name = "back-in-up"
		}
	case "rotate":
		if horizontal {
			name = "rotate-in-up-right"
		} else {
			name = "rotate-in-up-left"
		}
	case "light":
		if horizontal {
			name = "light-speed-in-right"
		} else {
			name = "light-speed-in-left"
		}
	case "roll":
		name = "roll-in"
	case "jack":
		name = "jack-in-the-box"
	}
	return core.EffectKeyframeName(core.KindEntrance, name)
}

func loopEffectKey(v string) string {
	name := ""
	switch v {
	case "glow":
		name = "glow"
	case "flash":
		name = "flash"
	}
	return core.EffectKeyframeName(core.KindLoop, name)
}

func deckEasing(p *Props) string {
	switch p.DeckTransition {
	case "spring":
		return core.EaseSpringOut
	case "ease-out":
		return "ease-out"
	case "linear":
		return "linear"
	}
	return "cubic-bezier(.22,.61,.36,1)"
}

func effectiveDeckDuration(p *Props) int {
	if p.DeckDuration < 200 {
		return 450
	}
	return p.DeckDuration
}

func deckTransform(offset, rot int, scaleStep float64, vertical bool) string {
	axis := "X"
	if vertical {
		axis = "Y"
	}

	return fmt.Sprintf("transform: translate%s(calc(var(--sky-deck-off, 0) * %d%%)) rotate(calc(var(--sky-deck-off, 0) * %ddeg)) scale(calc(1 - var(--sky-deck-abs, 0) * %s))",
		axis, offset, rot, fnum(scaleStep))
}

func dragCardTransform(angle float64, radius float64, cylinder bool) string {
	if cylinder {
		return fmt.Sprintf("transform: rotateY(calc(%sdeg + var(--sky-cardstack-rot, 0deg))) translateZ(min(%dpx, var(--sky-cardstack-side, 40vw)))",
			num(angle), int(radius))
	}
	return fmt.Sprintf("transform: rotate(calc(%sdeg + var(--sky-cardstack-rot, 0deg))) translateY(calc(-1 * min(%dpx, var(--sky-cardstack-side, 40vw)))) rotate(calc(-%sdeg - var(--sky-cardstack-rot, 0deg)))",
		num(angle), int(radius), num(angle))
}

func dragRadius(p *Props, n int, width, height string) float64 {
	if p.DragRadius > 0 {
		return float64(p.DragRadius)
	}
	cardW := cssPx(width, fallbackCardW)
	cardH := cssPx(height, fallbackCardH)
	if n < 2 {
		return cardH / 2
	}

	r := cardW / (2 * math.Sin(math.Pi/float64(n)))
	if min := cardH/2 + 24; r < min {
		r = min
	}
	return r
}

func pickEnum(v, def string, allowed ...string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return def
}

func cssPx(v string, fallback float64) float64 {
	if s, ok := strings.CutSuffix(v, "px"); ok {
		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && f > 0 {
			return f
		}
	}
	return fallback
}

func deckCSSVars(p *Props, n int, width, height string, vars map[string]string) {
	offset := effectiveDeckOffset(p)
	rot := effectiveDeckRotate(p)
	vertical := effectiveDeckDirection(p) == "vertical"

	if vertical && p.DeckOffset <= 0 {
		offset = defaultDeckOffsetVertical
		if p.DeckRotate <= 0 {
			rot = defaultDeckRotate / 2
		}
	}
	mid := float64(n-1) / 2.0

	maxOff := math.Max(mid, 1)
	cardW := cssPx(width, fallbackCardW)
	cardH := cssPx(height, fallbackCardH)
	tiltOut := cardW * math.Sin(float64(rot)*math.Pi/180) * maxOff * 0.35
	padY := math.Max(44, tiltOut)
	if vertical {
		padY = math.Max(padY, cardH*float64(offset)/100.0*maxOff+36)
	}
	trackH := cardH + 2*padY

	touchAction := "pan-y"
	if vertical {
		touchAction = "pan-x"
	}
	vars["deckTouchAction"] = touchAction
	vars["deckTrackMinHeight"] = fmt.Sprintf("min-height: %dpx", int(trackH))
	vars["deckDuration"] = ""
	vars["deckEasing"] = ""
	if p.DeckDuration > 0 {
		vars["deckDuration"] = strconv.Itoa(effectiveDeckDuration(p)) + "ms"
	}
	if p.DeckTransition != "" {
		vars["deckEasing"] = deckEasing(p)
	}
	kf := loopEffectKey(p.DeckHighlight)
	vars["deckHighlight"] = core.BoolVar(kf != "")
	vars["deckHighlightKey"] = kf
	vars["deckStage"] = core.BoolVar(p.DeckLayout == "stage")
}

func deckCards(p *Props, n int, width, height string) []map[string]string {
	offset := effectiveDeckOffset(p)
	rot := effectiveDeckRotate(p)
	scaleStep := float64(effectiveDeckScaleStep(p)) / 100
	vertical := effectiveDeckDirection(p) == "vertical"
	if vertical && p.DeckOffset <= 0 {
		offset = defaultDeckOffsetVertical
		if p.DeckRotate <= 0 {
			rot = defaultDeckRotate / 2
		}
	}
	mid := float64(n-1) / 2.0
	hueStep := float64(effectiveHueStep(p))
	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		static := float64(i) - mid
		cards = append(cards, map[string]string{
			"nth":       strconv.Itoa(i + 1),
			"static":    num(static),
			"staticAbs": num(math.Abs(static)),
			"transform": deckTransform(offset, rot, scaleStep, vertical),
			"hue":       fmt.Sprintf("%.0f", static*hueStep),
		})
	}
	return cards
}

func slideCSSVars(p *Props, vars map[string]string) {
	screen := strings.TrimSpace(p.SlideHeight)
	if screen == "" {
		screen = defaultSlideHeight
	}
	fallback := screen
	dvh := strings.HasSuffix(screen, "dvh")
	if dvh {
		fallback = strings.TrimSuffix(screen, "dvh") + "vh"
	}
	horizontal := p.SlideDirection == slideDirectionHorizontal
	overflowMain, overflowCross := "overflow-y: auto", "overflow-x: hidden"
	snapAxis := "y"
	stickyAxis := "top: 0"
	if horizontal {
		overflowMain, overflowCross = "overflow-x: auto", "overflow-y: hidden"
		snapAxis = "x"
		stickyAxis = "left: 0"
	}
	vars["slideFitViewport"] = core.BoolVar(p.SlideFit == slideFitViewport)
	vars["slideScreenDvh"] = core.BoolVar(dvh)
	vars["slideScreen"] = screen
	vars["slideScreenFallback"] = fallback
	vars["slideOverflowMain"] = overflowMain
	vars["slideOverflowCross"] = overflowCross
	vars["slideSnapAxis"] = snapAxis
	vars["slideHorizontal"] = core.BoolVar(horizontal)
	vars["slideStack"] = core.BoolVar(p.SlideStack)
	vars["slideStickyAxis"] = stickyAxis

	kf := slideEffectKeyframe(p)
	vars["slideEffect"] = core.BoolVar(kf != "")
	vars["slideEffectKey"] = kf
	highlight := loopEffectKey(p.SlideHighlight)
	vars["slideHighlight"] = core.BoolVar(highlight != "")
	vars["slideHighlightKey"] = highlight
}

func slideCards(n int) []map[string]string {
	cards := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		cards = append(cards, map[string]string{"nth": strconv.Itoa(i + 1)})
	}
	return cards
}

//go:embed cardstack.html
var cardstackTemplate string
