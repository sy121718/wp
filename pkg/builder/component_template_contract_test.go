package builder

import (
	"context"
	"errors"
	commerceport "go_wp/internal/builder/commerceport"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view/jet/jettest"
	"go_wp/pkg/view/ui"
)

type contractContent struct{}

func (contractContent) ResolveString(field string) (string, error) {
	switch field {
	case "product.options":
		return `[{"key":"color","name":"颜色","values":[{"key":"red","label":"红"},{"key":"blue","label":"蓝"}]}]`, nil
	case "product.variants":
		return `[{"id":"v1","sku":"SKU-1","price":"99","enabled":true,"options":{"color":"red"}}]`, nil
	default:
		return "示例值", nil
	}
}

// contractProductContent 在通用内容之上补齐商品详情/选择器需要的字段，
// 让规格组合、折扣、实时价格位等分支用真实 BuildView 进入模板，而不是静态字符串。
type contractProductContent struct{ contractContent }

func (contractProductContent) ResolveString(field string) (string, error) {
	switch field {
	case "product.name":
		return "示例商品", nil
	case "product.subtitle":
		return "示例副标题", nil
	case "product.priceRange":
		return "99", nil
	case "product.comparePrice":
		return "129", nil
	case "product.defaultImage":
		return "https://example.test/p.jpg", nil
	case "product.images":
		return `["https://example.test/p.jpg","https://example.test/p2.jpg"]`, nil
	case "product.description":
		return "<p>商品描述</p>", nil
	case "product.variants":
		return `[{"id":"v1","sku":"SKU-1","price":"99","enabled":true,"options":{"color":"red"}},{"id":"v2","sku":"SKU-2","price":"109","enabled":true,"options":{"color":"blue"}}]`, nil
	}
	return contractContent{}.ResolveString(field)
}

// contractProductRichContent 补齐分类/品牌/评分，用于商品详情的附加信息分支。
type contractProductRichContent struct{ contractProductContent }

func (contractProductRichContent) ResolveString(field string) (string, error) {
	switch field {
	case "product.categories":
		return `{"categories":[{"slug":"c1","name":"分类一"}],"brand":{"slug":"b1","name":"品牌一"}}`, nil
	case "product.rating":
		return "4.5", nil
	case "product.ratingCount":
		return "12", nil
	}
	return contractProductContent{}.ResolveString(field)
}

// contractNoAttributeContent 保留有效单 SKU，但不声明可选属性，覆盖规格选择器的空态文案分支。
type contractNoAttributeContent struct{ contractContent }

func (contractNoAttributeContent) ResolveString(field string) (string, error) {
	switch field {
	case "product.options":
		return "[]", nil
	case "product.variants":
		return `[{"id":"v1","sku":"SKU-1","price":"99","enabled":true,"options":{}}]`, nil
	default:
		return contractContent{}.ResolveString(field)
	}
}

// contractEmptyVariants 保留规格维度但清空变体组合，用于加购的“暂不可购买”分支。
type contractEmptyVariants struct{ contractContent }

func (contractEmptyVariants) ResolveString(field string) (string, error) {
	if field == "product.variants" {
		return "[]", nil
	}
	return contractContent{}.ResolveString(field)
}

// contractEmptyContent 让指定绑定字段返回空串，用于图集“无可见项”分支。
type contractEmptyContent struct{ contractContent }

func (contractEmptyContent) ResolveString(string) (string, error) {
	return "", nil
}

type contractProductExtraBlockContent struct{ contractEmptyContent }

func (contractProductExtraBlockContent) ResolveString(field string) (string, error) {
	if field == "product.extraBlockId" {
		return "shared", nil
	}
	return "", nil
}

// contractURLContent 让绑定字段返回安全 URL，用于按钮/图片的动态链接分支。
type contractURLContent struct{ contractContent }

func (contractURLContent) ResolveString(string) (string, error) {
	return "/from-binding", nil
}

// contractProductCardContent 给商品卡真实的图片/标题/价格/标签/链接字段。
type contractProductCardContent struct{ contractContent }

func (contractProductCardContent) ResolveString(field string) (string, error) {
	switch field {
	case "item.images":
		return `["https://example.test/p.jpg"]`, nil
	case "item.name":
		return "示例商品", nil
	case "item.priceRange":
		return "99", nil
	case "item.tags":
		return `["新品"]`, nil
	case "item.url":
		return "/shop/p1", nil
	}
	return contractContent{}.ResolveString(field)
}

type contractBlocks struct{}

func (contractBlocks) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	return []*core.Node{{ID: "block-heading", Type: "core.heading", Props: json.RawMessage(`{"text":"块内标题"}`)}}, nil
}

// contractEmptyBlocks 返回空块树，用于引用组件的 ref_empty 占位分支。
type contractEmptyBlocks struct{}

func (contractEmptyBlocks) ResolveBlockRoot(string) ([]*core.Node, error) {
	return nil, nil
}

// contractErrorBlocks 返回解析错误，用于引用组件的 ref_unavailable 占位分支。
type contractErrorBlocks struct{}

func (contractErrorBlocks) ResolveBlockRoot(string) ([]*core.Node, error) {
	return nil, errors.New("块读取失败")
}

// contractActionResolver 给测试上下文注入确定性的动作解析，用于动作分支。
func contractActionResolver(ctx *core.RenderContext) {
	ctx.SetActionResolver(func(node *core.Node, key string) (core.ResolvedAction, error) {
		switch key {
		case "back":
			return core.ResolvedAction{Kind: core.ActionPage, URL: "/back"}, nil
		case "checkout":
			return core.ResolvedAction{Kind: core.ActionPage, URL: "/checkout"}, nil
		case "login":
			return core.ResolvedAction{Kind: core.ActionPage, URL: "/login"}, nil
		case "authenticated":
			return core.ResolvedAction{Kind: core.ActionPage, URL: "/account"}, nil
		default:
			return core.ResolvedAction{Kind: core.ActionLocal, PartKey: "result"}, nil
		}
	})
}

// contractEmptyCollections 返回空集合，用于列表/堆叠的空态分支。
type contractEmptyCollections struct{ contractCollections }

func (contractEmptyCollections) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	return nil, nil
}

type contractCollections struct{}

func (contractCollections) ResolveCollection(_ context.Context, source string, _ map[string]string) ([]map[string]any, error) {
	// 文章集合返回真实发布地址，保留语言和栏目层级，不能复用商品链接或从 slug 重建。
	href := "/shop/p1"
	if source == "content:article" {
		href = "/en/news/article-1"
	}
	// 真实集合源返回去掉前缀的字段名（name/priceRange/...）与 slug；
	// item.* 前缀键是历史夹具，保留以免影响既有断言。
	return []map[string]any{{
		"id":                "row-1",
		"item.name":         "示例商品",
		"item.priceRange":   "¥99",
		"item.comparePrice": "¥129",
		"item.images":       []any{map[string]any{"url": "https://example.test/p.jpg", "alt": "商品图"}},
		"item.tags":         []any{"新品"},
		"item.url":          href,
		"item.options":      []any{map[string]any{"name": "颜色", "values": []any{"红"}}},
		"item.variants":     []any{map[string]any{"id": "v1", "title": "默认", "price": "99"}},
		"name":              "示例商品",
		"priceRange":        "99",
		"comparePrice":      "129",
		"images":            []any{"https://example.test/p.jpg"},
		"tags":              []any{"新品"},
		"url":               href,
		"title":             "示例文章",
		"excerpt":           "摘要",
		"slug":              "article-1",
		"image":             "https://example.test/a.jpg",
		"featuredImage":     "https://example.test/a.jpg",
	}}, nil
}

func (contractCollections) CollectionSchemas(context.Context) ([]source.CollectionSchema, error) {
	return []source.CollectionSchema{
		{Source: "content:product", Label: "商品", Fields: []string{"item.name", "item.priceRange"}},
		{Source: "content:article", Label: "文章", Fields: []string{"title", "excerpt"}},
	}, nil
}

func (contractCollections) CollectionFilterOptions(context.Context, string, string) (source.CollectionFilterOptions, error) {
	return source.CollectionFilterOptions{}, nil
}

type contractNavigation struct{}

func (contractNavigation) ResolveMenu(string, string) ([]core.NavigationItem, error) {
	return []core.NavigationItem{{Label: "首页", URL: "/"}, {Label: "产品", URL: "/shop"}}, nil
}

func (contractNavigation) ResolveNavigation(string, string) ([]core.NavigationItem, error) {
	return []core.NavigationItem{{Label: "首页", URL: "/"}}, nil
}

// contractPanelNavigation 给导航项挂上悬浮面板块，用于覆盖 sky-nav-panel 分支。
type contractPanelNavigation struct{ contractNavigation }

func (contractPanelNavigation) ResolveMenu(string, string) ([]core.NavigationItem, error) {
	return []core.NavigationItem{
		{Label: "首页", URL: "/"},
		{Label: "产品", URL: "/shop", PanelBlockID: "shared"},
	}, nil
}

func (contractPanelNavigation) ResolveNavigation(string, string) ([]core.NavigationItem, error) {
	return []core.NavigationItem{{Label: "首页", URL: "/"}, {Label: "产品", URL: "/shop", PanelBlockID: "shared"}}, nil
}

func fieldContractContext() *core.RenderContext {
	ctx := &core.RenderContext{
		Context:         context.Background(),
		CSS:             core.NewCSSBuckets(),
		Features:        core.NewFeatureSet(),
		IncompleteNodes: map[string]bool{},
		// 预览口径：编辑器画布加载的是预览编译，组件在这里也要按作者看到的样子渲染
		// （例如表格的 data-wb-field 编辑标记只在预览输出，见 table/jet.go）。
		AllowIncomplete: true,
		Content:         contractContent{},
		Block:           contractBlocks{},
		Collection:      contractCollections{},
		Navigation:      contractNavigation{},
		ProjectID:       "project-1",
		CurrentPath:     "/",
		Lang:            "zh-CN",
		Locales:         []core.LocaleLink{{Lang: "zh-CN", Href: "/", Current: true}, {Lang: "en-US", Href: "/en"}},
		Translate: func(key, fallback string) string {
			if fallback != "" {
				return fallback
			}
			return key
		},
		ImageDefaults: core.ImageDefaults{LazyLoad: true, Skeleton: true},
	}
	commerceport.SetProduct(ctx, contractCollections{})
	commerceport.SetCheckout(ctx, commerceport.CheckoutInput{
		Countries:      []commerceport.CheckoutCountry{{Code: "CN", Label: "中国"}},
		DefaultCountry: "CN",
	})
	ctx.SetSiteLinkResolver(func(path string) string { return "https://site.test" + path })
	ctx.SetArchiveEntity("product", "product-1")
	return ctx
}

type templateFieldCount struct {
	sub string
	n   int
}

type templateFieldFixture struct {
	name     string
	typ      string
	props    string
	actions  string
	children []string
	want     []string
	reject   []string
	counts   []templateFieldCount
	mutate   func(*core.RenderContext)
}

func fixtureDoc(f templateFieldFixture) string {
	children := ""
	if len(f.children) > 0 {
		children = `,"children":[` + strings.Join(f.children, ",") + `]`
	}
	actions := ""
	if f.actions != "" {
		actions = `,"actions":` + f.actions
	}
	return `{"id":"n1","type":"` + f.typ + `","props":` + f.props + children + actions + `}`
}

const contractTextChild = `{"id":"c1","type":"core.text","props":{"text":"子内容"}}`

const contractTwoChildren = `{"id":"c1","type":"core.text","props":{"text":"子内容"}},{"id":"c2","type":"core.text","props":{"text":"子内容二"}}`

var templateFieldFixtures = []templateFieldFixture{
	{name: "heading-highlight", typ: "core.heading", props: `{"text":"高亮标题","tag":"h2","highlightColor":"#fff000","subtitle":"副标题"}`, want: []string{"sky-heading-highlight", "副标题"}},
	{name: "heading-segments", typ: "core.heading", props: `{"text":"逐字标题","textAnim":"chars"}`, want: []string{"sky-h-seg"}},
	{name: "heading-words", typ: "core.heading", props: `{"text":"逐 词 标 题","textAnim":"words"}`, want: []string{"sky-h-seg"}},
	{name: "heading-plain", typ: "core.heading", props: `{"text":"普通标题"}`, want: []string{"普通标题"}},
	{name: "image-lightbox", typ: "core.image", props: `{"src":"https://example.test/a.jpg","clickAction":"lightbox","caption":"图注"}`, want: []string{"sky-lightbox", "图注"}},
	{name: "image-link", typ: "core.image", props: `{"src":"https://example.test/b.jpg","clickAction":"link","link":"https://example.test","linkTarget":"blank","linkRel":"nofollow"}`, want: []string{`href="https://example.test"`, "nofollow"}},
	{name: "image-plain", typ: "core.image", props: `{"src":"https://example.test/c.jpg","alt":"图片资源"}`, want: []string{`src="https://example.test/c.jpg"`}},
	{name: "image-plain-id", typ: "core.image", props: `{"src":"https://example.test/d.jpg"}`, want: []string{"<img"}},
	{name: "button-suffix", typ: "core.button", props: `{"text":"按钮","icon":{"source":"builtin","name":"arrow-right","position":"suffix"}}`, want: []string{"bt-icon"}},
	{name: "button-media-prefix", typ: "core.button", props: `{"text":"按钮","icon":{"source":"media","url":"https://example.test/i.png","position":"prefix"}}`, want: []string{"bt-icon"}},
	{name: "button-modal", typ: "core.button", props: `{"text":"弹窗","action":"modal","value":"dlg"}`, want: []string{`<button`, `type="button"`, `data-modal-open="dlg"`}},
	{name: "button-anchor", typ: "core.button", props: `{"text":"跳转","action":"anchor","value":"top"}`, want: []string{`href="#top"`}},
	{name: "button-binding", typ: "core.button", props: `{"text":"绑定","action":"link","binding":{"field":"article.url"}}`, mutate: func(ctx *core.RenderContext) { ctx.Content = contractURLContent{} }, want: []string{`href="/from-binding"`}},
	{name: "button-external-blank", typ: "core.button", props: `{"text":"外链","action":"external","value":"https://example.test","target":"blank","rel":"sponsored"}`, want: []string{`target="_blank"`, "noopener", "noreferrer", "sponsored"}},
	{name: "container", typ: "core.container", props: `{"tag":"div"}`, children: []string{contractTextChild}},
	{name: "container-link-anchor", typ: "core.container", props: `{"tag":"article","anchorId":"sec-1","linkUrl":"/case/evne","linkBlank":true,"linkLabel":"查看案例","layout":{"engine":"grid","grid":{"preset":{"desktop":"1.5-1"},"columnGap":{"desktop":"24px"},"rowGap":{"desktop":"24px"}}}}`, children: []string{contractTextChild}, want: []string{`id="sec-1"`, `class="sky-container-link"`, `href="https://site.test/case/evne"`, `target="_blank"`, `aria-label="查看案例"`}},
	{name: "container-bgslides", typ: "core.container", props: `{"tag":"div","visual":{"bgSlides":["https://example.test/bg.jpg"]}}`, want: []string{"sky-bg-slides", "background-image:url('https://example.test/bg.jpg')"}},
	{name: "container-shape-top", typ: "core.container", props: `{"tag":"div","styleEx":{"shapeDivider":"wave","shapeDividerPosition":"top"}}`, want: []string{"sky-shape-top", "<svg"}},
	{name: "container-drawer", typ: "core.container", props: `{"tag":"div","drawer":{"enabled":true,"side":"right","overlay":true}}`, want: []string{`id="sky-drawer-n1"`, `data-drawer-side="right"`, `data-drawer-overlay="true"`}},
	{name: "container-shape-bottom", typ: "core.container", props: `{"tag":"div","styleEx":{"shapeDivider":"curve"}}`, want: []string{"sky-shape-bottom", "<svg"}},
	{name: "accordion", typ: "core.accordion", props: `{"items":[{"title":"一"}]}`, children: []string{contractTextChild}},
	{name: "accordion-oneopen", typ: "core.accordion", props: `{"oneOpen":true,"borderless":true,"items":[{"title":"一","open":true},{"title":"二","open":true}]}`, children: []string{contractTextChild, `{"id":"c2","type":"core.text","props":{"text":"子内容二"}}`}, want: []string{"sky-accordion-borderless", `name="sky-acc-n1"`, "sky-accordion-title"}, counts: []templateFieldCount{{sub: "open>", n: 1}}},
	{name: "tabs", typ: "core.tabs", props: `{"tabs":[{"label":"一"},{"label":"二"}]}`, children: []string{contractTextChild, `{"id":"c2","type":"core.text","props":{"text":"子内容二"}}`}},
	{name: "tabs-vertical", typ: "core.tabs", props: `{"vertical":true,"tabs":[{"label":"一"},{"label":"二"}]}`, children: []string{contractTextChild, `{"id":"c2","type":"core.text","props":{"text":"子内容二"}}`}, want: []string{"sky-tabs-vertical"}, counts: []templateFieldCount{{sub: "sky-tab-panel", n: 2}, {sub: " checked", n: 1}}},
	{name: "marquee", typ: "core.marquee", props: `{"direction":"right"}`, children: []string{contractTextChild}},
	{name: "marquee-pause", typ: "core.marquee", props: `{"pauseOnHover":true,"direction":"right"}`, children: []string{contractTextChild}, want: []string{`data-pause-on-hover="1"`}, counts: []templateFieldCount{{sub: "sky-marquee-track", n: 2}}},
	{name: "slider", typ: "core.slider", props: `{"showArrows":true,"showDots":true}`, children: []string{contractTextChild}},
	{name: "slider-autoplay", typ: "core.slider", props: `{"autoplay":2.5,"loop":true,"showArrows":true,"showDots":true}`, children: []string{contractTextChild, `{"id":"c2","type":"core.text","props":{"text":"子内容二"}}`}, want: []string{`data-autoplay="2.5"`, `data-loop="1"`, "sky-slider-arrow"}, counts: []templateFieldCount{{sub: `class="sky-slider-dot"`, n: 2}}},
	{name: "imagecarousel", typ: "core.imagecarousel", props: `{"items":[{"url":"https://example.test/1.jpg","alt":"一","title":"第一张"},{"url":"https://example.test/2.jpg","alt":"二"}],"showArrows":true,"showDots":true}`, want: []string{`data-imgcarousel="n1"`, `data-effect="slide"`, "sky-imgcarousel-img", `fetchpriority="high"`, "sky-imgcarousel-caption"}, counts: []templateFieldCount{{sub: `class="sky-ifc-slide"`, n: 2}}},
	{name: "slot", typ: "core.slot", props: `{"name":"title"}`, want: []string{`data-sky-slot="title"`}},
	{name: "minicart", typ: "core.miniCart", props: `{}`},
	{name: "globalref", typ: "core.globalref", props: `{"blockId":"shared"}`, want: []string{"块内标题"}},
	{name: "globalref-missing", typ: "core.globalref", props: `{"blockId":"shared"}`, mutate: func(ctx *core.RenderContext) { ctx.Block = nil }, want: []string{"sky-globalref", `data-sky-degrade="ref_resolver_missing"`}},
	{name: "globalref-empty", typ: "core.globalref", props: `{"blockId":"shared"}`, mutate: func(ctx *core.RenderContext) { ctx.Block = contractEmptyBlocks{} }, want: []string{"sky-globalref", `data-sky-degrade="ref_empty"`}},
	{name: "globalref-unavailable", typ: "core.globalref", props: `{"blockId":"shared"}`, mutate: func(ctx *core.RenderContext) { ctx.Block = contractErrorBlocks{} }, want: []string{"sky-globalref", `data-sky-degrade="ref_unavailable"`}},
	{name: "layoutslot", typ: "core.layoutSlot", props: `{"slot":"header","blockId":"shared"}`, want: []string{"块内标题"}},
	{name: "layoutslot-frame", typ: "core.layoutSlot", props: `{"slot":"header","blockId":"shared"}`, mutate: func(ctx *core.RenderContext) { ctx.CanvasSlotFrames = true }, want: []string{"sky-slot-frame", `data-sky-slot="header"`, `data-sky-slot-ref="shared"`, `data-sky-slot-ref-kind="block"`}},
	{name: "layoutslot-empty", typ: "core.layoutSlot", props: `{"slot":"header","blockId":"shared"}`, mutate: func(ctx *core.RenderContext) { ctx.Block = contractEmptyBlocks{} }, want: []string{"sky-layoutslot", `data-sky-slot="header"`, `data-sky-degrade="ref_empty"`}},
	{name: "entityextraslot-pub-empty", typ: "core.entityExtraSlot", props: `{}`, mutate: func(ctx *core.RenderContext) {
		ctx.Content = contractEmptyContent{}
		ctx.AllowIncomplete = false
		ctx.CanvasSlotFrames = false
	}, reject: []string{"sky-entity-extra-slot"}},
	{name: "entityextraslot-edit-placeholder", typ: "core.entityExtraSlot", props: `{}`, mutate: func(ctx *core.RenderContext) {
		ctx.Content = contractEmptyContent{}
		ctx.AllowIncomplete = true
	}, want: []string{"sky-entity-extra-slot-placeholder"}},
	{name: "entityextraslot-expanded", typ: "core.entityExtraSlot", props: `{}`, mutate: func(ctx *core.RenderContext) { ctx.Content = contractProductExtraBlockContent{} }, want: []string{"sky-entity-extra-slot", "块内标题"}},
	{name: "entityextraslot-unavailable", typ: "core.entityExtraSlot", props: `{}`, mutate: func(ctx *core.RenderContext) {
		ctx.Content = contractProductExtraBlockContent{}
		ctx.Block = contractErrorBlocks{}
	}, want: []string{"sky-entity-extra-slot-placeholder", `data-sky-degrade="ref_unavailable"`}},
	{name: "collectionloop", typ: "core.collectionLoop", props: `{"source":"content:product","columns":2}`, children: []string{`{"id":"c1","type":"core.text","props":{"text":"占位"},"bindings":{"text":{"field":"item.name"}}}`}, want: []string{"sky-loop", "示例商品"}},
	{name: "collectionloop-empty", typ: "core.collectionLoop", props: `{"source":"content:product","emptyMode":"text","emptyText":"暂无商品"}`, mutate: func(ctx *core.RenderContext) { ctx.Collection = contractEmptyCollections{} }, children: []string{contractTextChild}, want: []string{"sky-loop-empty", "暂无商品"}},
	{name: "cardstack", typ: "core.cardstack", props: `{"trigger":"hover"}`, children: []string{contractTextChild}},
	{name: "cardstack-deck", typ: "core.cardstack", props: `{"trigger":"deck","deckArrows":true,"deckClick":"next","deckLoop":true}`, children: []string{contractTextChild}, want: []string{`data-cardstack-deck="0"`, `data-deck-click="next"`, `data-cardstack-loop="1"`, "sky-cardstack-arrow"}},
	{name: "cardstack-slide", typ: "core.cardstack", props: `{"trigger":"slide"}`, children: []string{contractTextChild}, want: []string{"data-cardstack-slide", "sky-cardstack-page"}},
	{name: "cardstack-collection", typ: "core.cardstack", props: `{"collectionSource":"content:article","cardTitleField":"title","cardTextField":"excerpt"}`, want: []string{"sky-cardstack--collection", "sky-cardstack-title", "示例文章"}},
	{name: "cardstack-collection-empty", typ: "core.cardstack", props: `{"collectionSource":"content:article","cardTitleField":"title"}`, mutate: func(ctx *core.RenderContext) { ctx.Collection = contractEmptyCollections{} }, want: []string{"sky-cardstack-empty", "暂无内容"}},
	{name: "cardstack-collection-hidden-empty", typ: "core.cardstack", props: `{"collectionSource":"content:article","collectionEmpty":"hide"}`, mutate: func(ctx *core.RenderContext) { ctx.Collection = contractEmptyCollections{} }, want: []string{"is-empty-hidden"}, reject: []string{"sky-cardstack-empty"}},
	{name: "cardstack-drag", typ: "core.cardstack", props: `{"trigger":"drag"}`, children: []string{contractTextChild}, want: []string{"data-cardstack-drag", "可拖拽旋转的卡片环"}},
	{name: "productlist", typ: "core.productList", props: `{"collectionSource":"content:product","layout":"grid","columns":"auto"}`},
	{name: "productlist-cards", typ: "core.productList", props: `{"collectionSource":"content:product"}`, want: []string{"示例商品", "¥ 99.00", "新品"}},
	{name: "productlist-collection-empty", typ: "core.productList", props: `{"collectionSource":"content:product"}`, mutate: func(ctx *core.RenderContext) {
		ctx.Collection = contractEmptyCollections{}
		commerceport.SetProduct(ctx, contractEmptyCollections{})
	}, want: []string{"sky-product-list-empty"}},
	{name: "productlist-empty", typ: "core.productList", props: `{}`, want: []string{"sky-product-list-empty", "暂无商品"}},
	{name: "articlelist", typ: "core.articleList", props: `{"collectionSource":"content:article"}`, want: []string{"示例文章"}},
	// 无数据源的 articleList 已不可达：NodeWithDefaults 会按组件库默认值补上 content:article，
	// 空态分支由下面的「有源但集合为空」夹具覆盖。
	{name: "articlelist-collection-empty", typ: "core.articleList", props: `{"collectionSource":"content:article"}`, mutate: func(ctx *core.RenderContext) { ctx.Collection = contractEmptyCollections{} }, want: []string{"sky-article-list-empty"}},
	{name: "articlelist-list-layout", typ: "core.articleList", props: `{"collectionSource":"content:article","display":"list"}`, want: []string{"--sky-al-cols: 1fr", `href="/en/news/article-1"`, "sky-article-list-excerpt"}},
	{name: "productselector", typ: "core.productSelector", props: `{}`, mutate: func(ctx *core.RenderContext) { ctx.Content = contractProductContent{} }, want: []string{"sky-selector-group", "sky-selector-variant-price", "颜色 红", "以结算时库存为准"}},
	{name: "productselector-single", typ: "core.productSelector", props: `{}`, want: []string{"sky-selector-group", `data-variant-row="v1"`, `name="color" value="red" checked`}, reject: []string{"sky-selector-empty", `value="blue"`}, counts: []templateFieldCount{{sub: `class="sky-selector-group"`, n: 1}}},
	{name: "productselector-no-attributes", typ: "core.productSelector", props: `{}`, mutate: func(ctx *core.RenderContext) { ctx.Content = contractNoAttributeContent{} }, want: []string{"sky-selector-empty", "该商品暂无可选规格"}, reject: []string{"sky-selector-group", "data-variant-picker", "data-variant-row"}},
	{name: "addtocart-single", typ: "core.addToCart", props: `{}`, want: []string{`<input type="hidden" name="variantId" value="v1">`, `action="/api/site/cart/ui/add"`}},
	{name: "addtocart-choose", typ: "core.addToCart", props: `{"showQuantity":true}`, mutate: func(ctx *core.RenderContext) { ctx.Content = contractProductContent{} }, want: []string{`<select class="form-select form-select--lg" name="variantId"`, `<option value="v1">颜色 红</option>`, `data-purchase-options`, `/api/site/product/purchase-options?productId=product-1`, `data-read-include="#purchase-n1"`}},
	{name: "addtocart-unavailable", typ: "core.addToCart", props: `{}`, mutate: func(ctx *core.RenderContext) { ctx.Content = contractEmptyVariants{} }, want: []string{"sky-cart-add-btn", "disabled", "暂不可购买"}, reject: []string{`data-write`, `hx-post=`, `data-site-cart`}},
	{name: "userforms", typ: "core.userForms", props: `{"mode":"login"}`},
	{name: "userforms-account", typ: "core.userForms", props: `{"mode":"account","showTitle":true}`, want: []string{`data-user-form="account"`, `data-user-section="account"`, "我的账号"}},
	{name: "userforms-register", typ: "core.userForms", props: `{"mode":"register"}`, want: []string{`data-user-form="register"`, "注册"}},
	{name: "userforms-profile", typ: "core.userForms", props: `{"mode":"profile"}`, want: []string{`data-user-form="profile"`, "账号资料"}},
	{name: "checkoutform", typ: "core.checkoutForm", props: `{}`, want: []string{`name="projectId" value="project-1"`, `<option value="CN" selected>中国</option>`}},
	{name: "checkoutform-noproject", typ: "core.checkoutForm", props: `{}`, mutate: func(ctx *core.RenderContext) { ctx.ProjectID = "" }, want: []string{"sky-checkout-unavailable", "结算表单暂不可用"}},
	{name: "checkoutform-billing", typ: "core.checkoutForm", props: `{"collectBilling":true,"submitLabel":"下单"}`, want: []string{`data-group="billing"`, "账单地址", `name="billAddress"`, "下单"}},
	{name: "checkoutform-actions", typ: "core.checkoutForm", props: `{}`, actions: `{"back":{"kind":"page","pageId":"p-back"},"success":{"kind":"local","partKey":"checkout"}}`, mutate: contractActionResolver, want: []string{`class="sky-checkout-back btn btn-ghost" href="/back"`, `data-component-action="success"`}},
	{name: "userforms-authenticated", typ: "core.userForms", props: `{"mode":"account"}`, actions: `{"authenticated":{"kind":"page","pageId":"p-account"}}`, mutate: contractActionResolver, want: []string{`data-component-action="authenticated"`, `data-action-url="/account"`}},
	{name: "carticon-checkout", typ: "core.cartIcon", props: `{}`, actions: `{"checkout":{"kind":"page","pageId":"p-checkout"}}`, mutate: contractActionResolver, want: []string{`class="sky-cart-checkout btn btn-primary btn-lg" href="/checkout"`}},
	{name: "orderlist-login", typ: "core.orderList", props: `{}`, actions: `{"login":{"kind":"page","pageId":"p-login"}}`, mutate: contractActionResolver, want: []string{`class="sky-orders-button btn btn-primary" href="/login"`}},
	{name: "form", typ: "core.form", props: `{}`},
	{name: "form-fields", typ: "core.form", props: `{"submitLabel":"发送","fields":[{"type":"text","label":"姓名","name":"name","required":true,"maxLength":50},{"type":"email","label":"邮箱","name":"email","placeholder":"you@example.test"},{"type":"textarea","label":"留言","name":"message"},{"type":"select","label":"主题","name":"topic","options":[{"value":"a","label":"甲"},{"value":"b","label":"乙"}]},{"type":"checkbox","label":"订阅","name":"subscribe"}]}`, want: []string{`type="checkbox"`, "<textarea", "data-ui-select", `<option value="a">甲</option>`, `maxlength="50"`, "发送"}},
	{name: "form-kinds", typ: "core.form", props: `{"fields":[{"type":"radio","label":"尺寸","name":"size","required":true,"options":[{"value":"s","label":"小"},{"value":"l","label":"大"}]},{"type":"number","label":"数量","name":"qty","min":"1","max":"9"},{"type":"tel","label":"电话","name":"tel","pattern":"[0-9]{3,11}"},{"type":"hidden","label":"来源","name":"from","value":"landing"},{"type":"heading","label":"选填内容"},{"type":"date","label":"日期","name":"day","min":"2026-01-01"},{"type":"range","label":"预算","name":"budget","min":"0","max":"100"},{"type":"url","label":"主页","name":"site","placeholder":"https://"}]}`, want: []string{`type="radio"`, `role="radiogroup"`, `min="1"`, `max="9"`, `pattern="[0-9]{3,11}"`, `<input type="hidden" name="from" value="landing">`, `role="heading"`, `type="date"`, `type="range"`, `type="url"`}},
	{name: "form-legacy-options", typ: "core.form", props: `{"fields":[{"type":"select","label":"主题","name":"topic","options":["甲","乙"]},{"type":"text","label":"词","name":"q"}]}`, want: []string{`<option value="甲">甲</option>`, `<option value="乙">乙</option>`}},
	{name: "form-submit-wiring", typ: "core.form", props: `{"fields":[{"type":"text","label":"词","name":"q"}]}`, want: []string{`method="post"`, `action="/api/site/form/submit"`, `data-write`, `data-write-session="visitor"`, `data-write-status`, `data-requires-js`}, reject: []string{"method=\"get\"", "action=\"/submit\""}},
	{name: "form-showif", typ: "core.form", props: `{"fields":[{"type":"select","label":"方式","name":"channel","options":[{"value":"phone","label":"电话"},{"value":"mail","label":"邮件"}]},{"type":"tel","label":"电话","name":"phone","showIfField":"channel","showIfValue":"phone"}]}`, want: []string{`data-show-if-field="channel"`, `data-show-if-value="phone"`}},
	{name: "gallery", typ: "core.gallery", props: `{"items":[{"url":"https://example.test/g.jpg","alt":"图集"}],"mode":"grid"}`},
	{name: "gallery-link-caption", typ: "core.gallery", props: `{"mode":"grid","clickAction":"link","defaultLink":"/shop/p1","captionMode":"below","items":[{"url":"https://example.test/g1.jpg","alt":"图一","caption":"图注一"}]}`, want: []string{"<figcaption>图注一", `href="https://site.test/shop/p1"`}},
	{name: "gallery-carousel", typ: "core.gallery", props: `{"mode":"carousel","items":[{"url":"https://example.test/s1.jpg","alt":"一"},{"url":"https://example.test/s2.jpg","alt":"二"}],"carousel":{"arrows":true,"dots":true,"autoplay":true,"interval":3000}}`, want: []string{"gallery-carousel", "gallery-dots", "gallery-prev", "data-carousel=", "sky-gslide-n1-0", `fetchpriority="high"`, `fetchpriority="low"`, `aria-label="第 1 张"`}},
	{name: "gallery-binding-empty", typ: "core.gallery", props: `{"mode":"grid","binding":{"field":"article.images"}}`, mutate: func(ctx *core.RenderContext) { ctx.Content = contractEmptyContent{} }, reject: []string{"gallery-carousel", "<img"}},
	{name: "gallery-binding-placeholder", typ: "core.gallery", props: `{"mode":"grid","binding":{"field":"article.images","placeholder":"https://example.test/ph.jpg"}}`, mutate: func(ctx *core.RenderContext) { ctx.Content = contractEmptyContent{} }, want: []string{"https://example.test/ph.jpg"}},
	{name: "gallery-carousel-noarrows", typ: "core.gallery", props: `{"mode":"carousel","carousel":{"dots":false,"arrows":false},"items":[{"url":"https://example.test/s1.jpg"}]}`, want: []string{"gallery-carousel"}, reject: []string{"gallery-prev", "gallery-dots"}},
	{name: "table", typ: "core.table", props: `{}`},
	{name: "table-full", typ: "core.table", props: `{"caption":"数据表","headers":["甲","乙"],"rows":[["1","2"]]}`, want: []string{`<caption data-wb-field="caption">数据表</caption>`, `<th scope="col" data-wb-field="header:0">甲</th>`, `<td data-wb-field="cell:0:0">1</td>`}},
	{name: "table-empty", typ: "core.table", props: `{"caption":"","headers":[],"rows":[]}`, want: []string{"<table"}, reject: []string{"<caption>", "<thead>", "<tbody>"}},
	{name: "faq", typ: "core.faq", props: `{"items":[{"question":"问","answer":"答"}]}`},
	{name: "faq-open-jsonld", typ: "core.faq", props: `{"items":[{"question":"问","answer":"答","open":true}]}`, want: []string{"open", "application/ld+json", `"@type":"FAQPage"`, "答"}},
	{name: "list", typ: "core.list", props: `{"items":[{"text":"项"}]}`},
	{name: "list-number-link", typ: "core.list", props: `{"style":"number","items":[{"text":"一"},{"text":"二","link":"/x"}]}`, want: []string{"sky-list-number", `href="https://site.test/x"`, "sky-list-text"}},
	{name: "list-dot", typ: "core.list", props: `{"style":"dot","items":[{"text":"点"}]}`, want: []string{"sky-list-dot"}},
	{name: "nav", typ: "core.nav", props: `{}`},
	{name: "nav-panel", typ: "core.nav", props: `{"menu":"header"}`, mutate: func(ctx *core.RenderContext) {
		ctx.Navigation = contractPanelNavigation{}
		ctx.SetPanelRenderer(func(string) (string, error) {
			return `<div class="nav-panel-body">面板内容</div>`, nil
		})
	}, want: []string{"sky-nav-panel", `<div class="nav-panel-body">面板内容</div>`}},
	{name: "card-image", typ: "core.card", props: `{"title":"卡片","text":"正文","imageSrc":"https://example.test/c.jpg","label":"查看","buttonLink":"/shop"}`},
	{name: "card-plain", typ: "core.card", props: `{"title":"简卡","text":"正文","label":"","buttonLink":""}`, want: []string{"简卡"}, reject: []string{"sky-card-btn", "<img"}},
	{name: "infobox", typ: "core.infobox", props: `{}`},
	{name: "infobox-media-link", typ: "core.infobox", props: `{"mediaImage":"https://example.test/i.jpg","mediaAlt":"图","link":"/go","label":"去看看","title":"标题"}`, want: []string{"sky-infobox-media", "sky-infobox-btn", `href="https://site.test/go"`}},
	{name: "infobox-icon", typ: "core.infobox", props: `{"icon":"star","subtitle":"副标题","text":"正文"}`, want: []string{"sky-infobox-icon", "sky-infobox-subtitle"}},
	{name: "video-local", typ: "core.video", props: `{"url":"https://example.test/v.mp4","poster":"https://example.test/p.jpg","captionsSrc":"https://example.test/c.vtt","autoplay":true,"loop":true,"muted":true,"controls":true}`},
	{name: "video-youtube", typ: "core.video", props: `{"url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ"}`, want: []string{"<iframe", "https://www.youtube.com/embed/dQw4w9WgXcQ"}},
	{name: "video-vimeo", typ: "core.video", props: `{"url":"https://vimeo.com/76979871"}`, want: []string{"<iframe", "https://player.vimeo.com/video/76979871"}},
	{name: "breadcrumb-items", typ: "core.breadcrumb", props: `{"items":[{"label":"产品","url":"/shop"},{"label":"详情"}]}`},
	{name: "breadcrumb-derived-jsonld", typ: "core.breadcrumb", props: `{"homeLabel":"首页","jsonLd":true}`, mutate: func(ctx *core.RenderContext) { ctx.CurrentPath = "/shop/p1" }, want: []string{"sky-breadcrumb-link", `aria-current="page"`, "application/ld+json", `"@type":"BreadcrumbList"`}},
	{name: "breadcrumb-hidehome", typ: "core.breadcrumb", props: `{"hideHome":true,"items":[{"label":"首页","url":"/"},{"label":"产品","url":"/shop"}]}`, want: []string{"产品", `href="https://site.test/shop"`}, reject: []string{`href="https://site.test/"`}},
	{name: "divider-text", typ: "core.divider", props: `{"inset":{"kind":"text","text":"分隔"}}`, want: []string{`class="dt-inset dt-inset-text"`, "分隔"}},
	{name: "divider-plain", typ: "core.divider", props: `{"inset":{"kind":"none"}}`, want: []string{"<hr"}},
	{name: "divider-icon", typ: "core.divider", props: `{"inset":{"kind":"icon","iconName":"star"}}`, want: []string{"dt-inset", "<svg"}},
	{name: "quote-source", typ: "core.quote", props: `{"text":"引用内容","author":"作者","source":"https://example.test"}`},
	{name: "quote-author", typ: "core.quote", props: `{"text":"引用内容","author":"作者"}`, want: []string{"<cite>作者</cite>"}},
	{name: "counter-prefix", typ: "core.counter", props: `{"prefix":"$","suffix":"+","end":100}`},
	{name: "counter-decimals", typ: "core.counter", props: `{"end":12.5,"decimals":2,"label":"指标"}`, want: []string{"12.50", "sky-counter-label", "data-counter"}},
	{name: "countdown-nodays", typ: "core.countdown", props: `{"targetDate":"2030-01-01 00:00:00","showDays":false}`, want: []string{`data-target="2030-01-01T00:00:00Z"`, `data-unit="hours"`}, reject: []string{`data-unit="days"`}},
	{name: "languages", typ: "core.languages", props: `{}`},
	{name: "languages-code", typ: "core.languages", props: `{"showCode":true}`, want: []string{"简体中文 (zh-CN)", "English (en-US)", "sky-lang-current", `hreflang="en-US"`}},
	{name: "languages-single", typ: "core.languages", props: `{}`, mutate: func(ctx *core.RenderContext) {
		ctx.Locales = []core.LocaleLink{{Lang: "zh-CN", Href: "/", Current: true}}
	}, reject: []string{"sky-lang-list"}},
	{name: "progress-label", typ: "core.progress", props: `{"value":60,"max":100,"label":"完成度"}`, want: []string{"sky-progress-label", "完成度", `aria-valuenow="60"`, `aria-valuemax="100"`}},
	{name: "progress-nolabel", typ: "core.progress", props: `{"value":10,"max":0,"label":""}`, want: []string{`aria-valuenow="10"`, `aria-valuemax="100"`}, reject: []string{"sky-progress-label"}},
	{name: "badge", typ: "core.badge", props: `{"text":"新品","variant":"outline","color":"#f00"}`, want: []string{"sky-badge", "新品", `aria-label="新品"`}},
	{name: "statcard", typ: "core.statcard", props: `{"label":"月活","value":"24,800","delta":"+12%","deltaTone":"up","sparkline":"10,14,18,24"}`, want: []string{"sky-statcard", "月活", "24,800", "+12%", "sky-stat-spark"}},
	{name: "datalist", typ: "core.datalist", props: `{"title":"参数","layout":"grid","columns":2,"items":[{"label":"材质","text":"铝合金","highlight":true},{"label":"重量","text":"180g"}]}`, want: []string{"sky-datalist", "参数", "铝合金", "180g", "is-highlight"}},
	{name: "stepmeter", typ: "core.stepmeter", props: `{"steps":[{"label":"准备","value":5}]}`, want: []string{"data-stepmeter"}},
	{name: "tabdial", typ: "core.tabdial", props: `{"options":"甲\n乙"}`, want: []string{"data-tabdial"}},
	{name: "distanceboard", typ: "core.distanceboard", props: `{}`, want: []string{"data-distanceboard"}},
	{name: "layerexplorer", typ: "core.layerexplorer", props: `{}`, want: []string{"data-layerexplorer"}},
	{name: "imagelens", typ: "core.imagelens", props: `{"src":"https://example.test/a.jpg"}`, want: []string{"data-image-lens"}},
	{name: "materialpreview", typ: "core.materialpreview", props: `{"shape":"chair"}`, want: []string{"weave-"}},
	{name: "spacefit", typ: "core.spacefit", props: `{"items":[{"width":"36","label":"小桌"}]}`, want: []string{"data-space-fit"}},
	{name: "productplan", typ: "core.productplan", props: `{"mode":"list","text":"清单"}`, want: []string{"data-plan-hub"}},
	{name: "barlist-bars", typ: "core.barlist", props: `{"title":"来源","mode":"bars","showPercent":true,"items":[{"label":"搜索","value":60},{"label":"直接","value":40}]}`, want: []string{"sky-barlist", "来源", "60.0%", "40.0%"}},
	{name: "barlist-segment", typ: "core.barlist", props: `{"mode":"segment","showPercent":true,"items":[{"label":"A","value":30},{"label":"B","value":70}]}`, want: []string{"sky-barlist", "sky-barlist-track", "sky-barlist-seg", "30.0%"}},
	{name: "stepper", typ: "core.stepper", props: `{"current":2,"steps":[{"label":"填写"},{"label":"确认"},{"label":"完成"}]}`, want: []string{"sky-stepper", `aria-current="step"`, "sky-step is-done", "sky-step is-current", "填写", "确认", "完成"}, counts: []templateFieldCount{{sub: `<li class="sky-step`, n: 3}}},
	{name: "stepper-vertical-numbers", typ: "core.stepper", props: `{"current":1,"orientation":"vertical","showNumbers":true,"steps":[{"label":"A"},{"label":"B"}]}`, want: []string{"sky-stepper", ">1<", ">2<"}},
	{name: "dockmenu", typ: "core.dockmenu", props: `{"items":[{"label":"首页","icon":"house","url":"/"},{"label":"外链","icon":"mail","url":"https://example.com"}]}`, want: []string{"sky-dock", "sky-dock-item", `href="/"`, `target="_blank"`, "首页", "<svg"}, counts: []templateFieldCount{{sub: `<li class="sky-dock-item">`, n: 2}}},
	{name: "tabs-segmented", typ: "core.tabs", props: `{"navStyle":"segmented","tabs":[{"label":"日","icon":"sun"},{"label":"月"}]}`, children: []string{contractTextChild, `{"id":"c2","type":"core.text","props":{"text":"子内容二"}}`}, want: []string{"sky-tabs-icon", "<svg", "日", "月"}, counts: []templateFieldCount{{sub: "sky-tab-panel", n: 2}}},
	{name: "filterchips", typ: "core.filterchips", props: `{"name":"tag","multiple":true,"items":[{"label":"新品","active":true},{"label":"热卖"}]}`, want: []string{"sky-chips", `aria-pressed="true"`, `aria-pressed="false"`, `data-value="新品"`, `name="tag"`}, counts: []templateFieldCount{{sub: `<button type="button" class="sky-chip`, n: 2}}},
	{name: "flowmenu", typ: "core.flowmenu", props: `{"items":[{"label":"首页","url":"/"},{"label":"外链","url":"https://example.com"}],"scrollSpeed":10}`, want: []string{"sky-fm", "sky-fm-item", "sky-fm-row", "sky-fm-band-l", "sky-fm-zone-l", "sky-fm-track", `target="_blank"`, "首页", "外链"}, counts: []templateFieldCount{{sub: `<li class="sky-fm-item">`, n: 2}}},
	{name: "arcgallery", typ: "core.arcgallery", props: `{"items":[{"url":"https://example.test/a.jpg","alt":"图一","caption":"说明"},{"url":"https://example.test/b.jpg","caption":"图二"}],"radius":"900px"}`, want: []string{"sky-ag", "sky-ag-stage", "sky-ag-item", "sky-ag-card", "sky-ag-cap", `src="https://example.test/a.jpg"`, `alt="图一"`, "说明", `alt="图二"`}, counts: []templateFieldCount{{sub: `class="sky-ag-item"`, n: 2}}},
	{name: "cookiebanner", typ: "core.cookiebanner", props: `{"text":"本站使用 Cookie","acceptText":"同意","rejectText":"拒绝","position":"bottom","storageKey":"ck"}`, want: []string{"sky-cb", "sky-cb-text", "sky-cb-actions", "sky-cb-accept", "本站使用 Cookie", "同意", "拒绝", `data-position="bottom"`, `data-storage-key="ck"`}},
	{name: "announcementbar", typ: "core.announcementbar", props: `{"text":"限时优惠","bgColor":"#222","textColor":"#fff","height":36,"marquee":true}`, want: []string{"sky-ab", "sky-ab-track", "sky-ab-text", "限时优惠", `data-copy="`}},
	{name: "dialog", typ: "core.dialog", props: `{"trigger":"打开","title":"提示","content":"正文","role":"dialog","closeText":"关闭"}`, want: []string{"sky-dlg", "<dialog", "sky-dlg-panel", "sky-dlg-title", "sky-dlg-content", "sky-dlg-close", "打开", "提示", "正文", "关闭"}},
	{name: "dialog-children", typ: "core.dialog", props: `{"trigger":"打开","title":"提示","modalId":"promoDlg","hideTrigger":true}`, children: []string{contractTextChild}, want: []string{`data-modal-id="promoDlg"`, "sky-dlg-body", "子内容"}, reject: []string{"sky-dlg-trigger"}},
	{name: "brandlogo-text", typ: "core.brandlogo", props: `{"mode":"text","text":"ACME","subtitle":"品牌副标题","href":"/"}`, want: []string{"sky-logo", "sky-logo-text", "sky-logo-sub", "ACME", "品牌副标题", `href="/"`}},
	{name: "brandlogo-image", typ: "core.brandlogo", props: `{"mode":"image","imageSrc":"https://example.test/logo.svg","imageAlt":"品牌标志"}`, want: []string{"sky-logo", "sky-logo-img", `src="https://example.test/logo.svg"`, `alt="品牌标志"`}},
	{name: "badge-count", typ: "core.badge", props: `{"count":100,"maxCount":99,"dot":true,"link":"/new"}`, want: []string{"sky-badge", "sky-badge-dot", "99+", `href="https://site.test/new"`}},
	{name: "compareimage", typ: "core.compareimage", props: `{"beforeSrc":"https://example.test/a.jpg","afterSrc":"https://example.test/b.jpg","initialPos":40}`, want: []string{"sky-ci", `src="https://example.test/a.jpg"`, `src="https://example.test/b.jpg"`, `type="range"`, "--sky-ci-pos:40%", "处理前", "处理后"}},
	{name: "hamburger", typ: "core.hamburger", props: `{"items":[{"label":"首页","url":"/"},{"label":"外链","url":"https://x.com"}]}`, want: []string{"sky-hb", "sky-hb-bars", "sky-hb-panel", `href="/"`, `target="_blank"`, "首页"}, counts: []templateFieldCount{{sub: `class="sky-hb-link"`, n: 2}}},
	{name: "pricingtoggle", typ: "core.pricingtoggle", props: `{"plans":[],"monthlyPrice":"99","yearlyPrice":"990","badge":"省17%"}`, want: []string{"sky-pt", "sky-pt-switch", "sky-pt-btn", "sky-pt-price", "99", "990", "省17%", `aria-pressed="true"`}},
	{name: "pricingtoggle-plans", typ: "core.pricingtoggle", props: `{"plans":[{"name":"Pro","monthlyPrice":"99","yearlyPrice":"79","features":"无限站点;优先支持","featured":true,"badge":"推荐","ctaText":"开通","ctaUrl":"/buy"}]}`, want: []string{"sky-pt-grid", "sky-pt-card is-featured", "无限站点", "推荐", `href="https://site.test/buy"`}},
	{name: "sidebarcollapse", typ: "core.sidebarcollapse", props: `{"title":"后台","defaultOpen":true,"items":[{"label":"订单","icon":"shopping-cart","url":"/o","active":true}]}`, want: []string{"sky-sbc", "sky-sbc-head", "sky-sbc-item", "is-active", `aria-current="page"`, "订单", `href="/o"`}},
	{name: "treemenu", typ: "core.treemenu", props: `{"activeText":"手机","items":[{"label":"产品","children":[{"label":"手机","url":"#"}]}]}`, want: []string{"sky-tm", "sky-tm-branch", "sky-tm-sub", "is-active", "产品", "手机"}, counts: []templateFieldCount{{sub: `class="sky-tm-sub"`, n: 1}}},
	{name: "multicard", typ: "core.multicard", props: `{"name":"plan","columns":2,"cards":[{"label":"基础","desc":"个人","checked":true},{"label":"专业"}]}`, want: []string{"sky-mc", "sky-mc-card", "sky-mc-tick", "基础", "个人", `name="plan"`, "checked"}, counts: []templateFieldCount{{sub: `class="sky-mc-card"`, n: 2}}},
	{name: "bottomsheet", typ: "core.bottomsheet", props: `{"trigger":"打开","title":"筛选","content":"选择条件"}`, want: []string{"sky-bs", "sky-bs-trigger", "sky-bs-sheet", `role="dialog"`, "打开", "筛选", "选择条件"}},
	{name: "bottomsheet-children", typ: "core.bottomsheet", props: `{"trigger":"打开","title":"筛选","modalId":"filterSheet"}`, children: []string{contractTextChild}, want: []string{`data-modal-id="filterSheet"`, "sky-bs-body", "子内容"}},
	{name: "fabmenu", typ: "core.fabmenu", props: `{"mainLabel":"操作","actions":[{"label":"新建","url":"/new"},{"label":"外链","url":"https://x.com"}]}`, want: []string{"sky-fab", "sky-fab-main", "sky-fab-act", `href="/new"`, `target="_blank"`, "新建", "外链"}, counts: []templateFieldCount{{sub: `class="sky-fab-act"`, n: 2}}},
	{name: "dockmenu-nolink", typ: "core.dockmenu", props: `{"items":[{"label":"无链接","icon":"star"}]}`, want: []string{`role="img"`, "无链接"}, reject: []string{`href=""`}},
	{name: "stepper", typ: "core.stepper", props: `{"current":2,"steps":[{"label":"填写"},{"label":"确认"},{"label":"支付"}]}`, want: []string{"sky-stepper", "sky-step-dot", "sky-step-label", "填写", "确认", "支付", `aria-current="step"`, `data-progress="50"`, "is-done", "is-current"}, counts: []templateFieldCount{{sub: `<li class="sky-step`, n: 3}}},
	{name: "stepper-all-done", typ: "core.stepper", props: `{"current":3,"showNumbers":true,"steps":[{"label":"一"},{"label":"二"},{"label":"三"}]}`, want: []string{"sky-stepper", "is-done", "<svg"}},
	{name: "timeline-tree", typ: "core.timeline", props: `{"mode":"tree","items":[{"tag":"01","title":"灵感","desc":"起点"},{"tag":"02","title":"上线","desc":"发布"}]}`, want: []string{"sky-timeline", "sky-tl-tree", "sky-tl-item", "灵感", "上线"}, counts: []templateFieldCount{{sub: `class="sky-tl-item`, n: 2}}},
	{name: "timeline-ring", typ: "core.timeline", props: `{"mode":"ring","activeIndex":2,"items":[{"tag":"01","title":"第一步"},{"tag":"02","title":"第二步"},{"tag":"03","title":"第三步"}]}`, want: []string{"sky-timeline", "sky-tl-ring", "sky-tl-orbit", "sky-tl-stage", "第二步"}},
	{name: "icon", typ: "core.icon", props: `{"iconName":"heart","size":"20px"}`, want: []string{"sky-icon", "<svg"}},
	{name: "social-buttons", typ: "core.social_buttons", props: `{"items":[{"platform":"github","url":"https://github.com/x"},{"platform":"x","url":"https://x.com/x"}]}`, want: []string{"sky-social", "sky-social-btn", `href="https://github.com/x"`, `aria-label="GitHub"`, `data-platform="github"`}, counts: []templateFieldCount{{sub: `class="sky-social-btn"`, n: 2}}},
	{name: "spacer", typ: "core.spacer", props: `{"advanced":{"height":{"desktop":"80px","tablet":"48px","mobile":"24px"}}}`, want: []string{"sky-c-n1"}},
	{name: "rating", typ: "core.rating", props: `{}`},
	{name: "rating-empty", typ: "core.rating", props: `{"value":0,"max":3}`, want: []string{"sky-star", "评分 0 / 3"}, reject: []string{"sky-star-half"}, counts: []templateFieldCount{{sub: `class="sky-star"`, n: 3}}},
	{name: "shapedivider", typ: "core.shapedivider", props: `{}`},
	{name: "shapedivider-drift", typ: "core.shapedivider", props: `{"shape":"wave","layers":3,"animate":"drift"}`, want: []string{"sd-l2", "sd-l3", `fill-opacity="0.55"`, `fill-opacity="0.3"`}},
	{name: "text", typ: "core.text", props: `{}`},
	{name: "text-rich", typ: "core.text", props: `{"mode":"richtext","text":"<p>正文</p>"}`, want: []string{"<p>正文</p>"}},
	{name: "text-plain-tag", typ: "core.text", props: `{"mode":"plaintext","plainTag":"span","text":"行内"}`, want: []string{"<span>行内</span>"}},
	{name: "carticon", typ: "core.cartIcon", props: `{}`},
	{name: "carticon-inline", typ: "core.cartIcon", props: `{"mode":"inline"}`, want: []string{"sky-cart-inline-title", `data-write-host`, `/api/site/cart/ui?projectId=project-1`, `data-read-swap="innerHTML"`}},
	{name: "carticon-notice", typ: "core.cartIcon", props: `{}`, mutate: func(ctx *core.RenderContext) { ctx.ProjectID = "" }, want: []string{"sky-cart-icon-notice", "未取到站点工程"}},
	{name: "searchresults", typ: "core.searchResults", props: `{}`},
	{name: "searchresults-placeholder", typ: "core.searchResults", props: `{"placeholder":"搜一下"}`, want: []string{`placeholder="搜一下"`, "data-site-search"}},
	{name: "searchresults-modal", typ: "core.searchResults", props: `{"mode":"modal","triggerLabel":"点此搜索"}`, want: []string{"data-search-modal", "data-search-open", "点此搜索", "data-search-dialog"}},
	{name: "searchresults-notice", typ: "core.searchResults", props: `{}`, mutate: func(ctx *core.RenderContext) { ctx.ProjectID = "" }, want: []string{"sky-search-notice"}},
	{name: "orderlist", typ: "core.orderList", props: `{}`},
	{name: "orderlist-title", typ: "core.orderList", props: `{"title":"订单中心","pageSize":5}`, want: []string{"订单中心", "limit=5", "data-site-orders"}},
	{name: "orderlist-notice", typ: "core.orderList", props: `{}`, mutate: func(ctx *core.RenderContext) { ctx.ProjectID = "" }, want: []string{"订单暂不可用"}},
	{name: "infoboxcarousel", typ: "core.infoboxcarousel", props: `{"items":[{"visualType":"number","iconText":"01.","title":"第一张","subtitle":"副标题","content":"描述","buttonText":"按钮","link":"/about"},{"visualType":"icon","image":"https://example.test/i.png","title":"第二张"},{"visualType":"background","image":"https://example.test/b.png","overlay":50,"title":"第三张","link":"https://example.test/x","linkTarget":"_blank"}],"showArrows":true,"showDots":true}`, want: []string{"data-slider=\"n1\"", "sky-slider-track", "sky-ifc-card", "sky-ifc-number", ">01.<", "sky-ifc-icon", "sky-ifc-card is-bg", "--sky-ifc-bg:url(", "--sky-ifc-overlay:0.50", `target="_blank"`, "sky-slider-dot"}, reject: []string{"sky-render-failed", "sky-ifc-btn\"></span>"}, counts: []templateFieldCount{{sub: `class="sky-slide"`, n: 3}, {sub: `class="sky-slider-dot"`, n: 3}}},
	{name: "productgallery", typ: "core.productGallery", props: `{"dataMode":"static","demoImages":[{"url":"/a.jpg","alt":"图A"},{"url":"/b.jpg","alt":"图B"}]}`, want: []string{"data-product-gallery", "sky-pg-thumbs", `data-pg-src="/a.jpg"`}},
	{name: "productspecs", typ: "core.productSpecs", props: `{"dataMode":"static","specs":[{"group":"声学","name":"阻抗","value":"32Ω"}]}`, want: []string{"sky-pspec", "声学", "32Ω"}},
	{name: "articletoc", typ: "core.articleToc", props: `{"dataMode":"static","demoItems":"第一章\n第二章"}`, want: []string{"data-article-toc", "第一章", "第二章"}},
	{name: "articlecontent", typ: "core.articleContent", props: `{"dataMode":"static","demoBody":"<h2>章节</h2><p>正文内容</p>"}`, want: []string{"data-article-progress", "正文内容"}},
	{name: "postnav", typ: "core.postNav", props: `{"dataMode":"static","demoPrevTitle":"前一篇","demoNextTitle":"后一篇"}`, want: []string{"sky-pnav", "前一篇", "后一篇"}},
	{name: "entitycomments", typ: "core.entityComments", props: `{"dataMode":"static","heading":"读者评论","showRatingSummary":true}`, want: []string{"sky-ec", "读者评论", "陈先生", "36 条评价", "5星", "1星"}, reject: []string{"%!", "%s"}},
	{name: "producttabs", typ: "core.productTabs", props: `{"dataMode":"static","heading":"推荐好物","tabs":[{"title":"热销","limit":2}]}`, want: []string{"data-product-tabs-showcase", "推荐好物", "热销"}},
	{name: "productcategories", typ: "core.productCategories", props: `{"dataMode":"static","heading":"按品类选购","items":[{"name":"耳机","slug":"headphones"}]}`, want: []string{"sky-pcat", "按品类选购", "耳机"}},
	{name: "productbrands", typ: "core.productBrands", props: `{"dataMode":"static","heading":"合作矩阵","items":[{"name":"SONIC","slug":"sonic"}]}`, want: []string{"sky-pbrand", "合作矩阵", "SONIC"}},
	{name: "producthotspot", typ: "core.productHotspot", props: `{"sceneImage":"https://example.test/s.jpg","spots":[{"title":"台灯","x":40,"y":50,"price":"299"}]}`, want: []string{"data-product-hotspot", "台灯", "¥299"}},
	{name: "catalogexplorer", typ: "core.catalogExplorer", props: `{"dataMode":"static","heading":"精选目录"}`, want: []string{"data-catalog-explorer", "精选目录", "Studio Pro"}},
	{name: "productnav", typ: "core.productNav", props: `{"dataMode":"static","demoTitle":"旗舰耳机"}`, want: []string{"sky-pnv", "旗舰耳机", "上一件"}},
	{name: "articletags", typ: "core.articleTags", props: `{"dataMode":"static","demoTags":"设计,性能"}`, want: []string{"data-article-tags", "#设计", "#性能"}},
	{name: "acrylicorbit", typ: "core.acrylicorbit", props: `{"items":[{"title":"卡片一","tag":"01","metric":"0ms","desc":"说明一"},{"title":"卡片二","tag":"02","metric":"99%","desc":"说明二"},{"title":"卡片三","tag":"03","metric":"100%","desc":"说明三"}]}`, want: []string{"sky-acrylicorbit", "卡片一"}},
	{name: "deckstage", typ: "core.deckstage", props: `{"items":[{"title":"展台一","subtitle":"sub1","category":"Video","desc":"描述一","cover":"/static/img/arc-sample-1.svg","badge":"STUDIO","meta":"plugins/video","buttonText":"Open","link":"/a"},{"title":"展台二","subtitle":"sub2","category":"3D","desc":"描述二","cover":"/static/img/arc-sample-2.svg","badge":"WEBGL","meta":"plugins/3d","buttonText":"Open","link":"/b"}],"showFilter":true,"showCounter":true,"showArrows":true}`, want: []string{"sky-deckstage", "展台一", "sky-ds-filters"}},
	{name: "avatarstack", typ: "core.avatarstack", props: `{"items":[{"name":"林晓","initials":"L","role":"设计"},{"name":"陈默","initials":"C","role":"前端"}],"extraCount":3,"caption":"5 人在线"}`, want: []string{"sky-avatarstack", "林晓", "+3"}},
	{name: "balancepoll", typ: "core.balancepoll", props: `{"question":"偏爱哪种节奏？","leftLabel":"克制","rightLabel":"弹性","leftVotes":60,"rightVotes":40}`, want: []string{"sky-balancepoll", "克制", "60%"}},
	{name: "genevapager", typ: "core.genevapager", props: `{"items":[{"title":"页卡一","subtitle":"01","metric":"240Hz","desc":"说明一"},{"title":"页卡二","subtitle":"02","metric":"0ms","desc":"说明二"},{"title":"页卡三","subtitle":"03","metric":"100%","desc":"说明三"}]}`, want: []string{"sky-genevapager", "页卡一"}},
	{name: "glassmetrics", typ: "core.glassmetrics", props: `{"items":[{"title":"响应速度","value":"18ms","delta":"+12%","tone":"up","caption":"更快"}]}`, want: []string{"sky-glassmetrics", "响应速度", "18ms"}},
	{name: "interactivepad", typ: "core.interactivepad", props: `{"variant":"magnet","title":"磁吸实验","hint":"移动鼠标"}`, want: []string{"sky-interactivepad", "data-interactivepad", "磁吸实验"}},
	{name: "matrixdigits", typ: "core.matrixdigits", props: `{"readings":"99%\n60FPS","caption":"实时节点"}`, want: []string{"sky-matrixdigits", "data-matrixdigits", "实时节点"}},
	{name: "audio", typ: "core.audio", props: `{"title":"Midnight Radio","subtitle":"Lo-Fi","variant":"vinyl","loop":true}`, want: []string{"sky-audio", "data-audio-player", "Midnight Radio"}},
	{name: "motionart", typ: "core.motionart", props: `{"variant":"infinity","caption":"无限轨迹","showCard":true}`, want: []string{"sky-motionart", "data-motionart", "无限轨迹"}},
	{name: "ditherbg", typ: "core.ditherbg", props: `{"preset":"prism","style":"dither","tone":"olive","showToggle":true,"caption":"kilnea"}`, want: []string{"sky-ditherbg", "data-ditherbg", "kilnea"}},
	{name: "reaction", typ: "core.reaction", props: `{"items":[{"emoji":"👍","label":"赞赏","count":10}],"showLabel":true,"showTotal":true}`, want: []string{"sky-reaction", "赞赏", "10"}},
	{name: "scramble", typ: "core.scramble", props: `{"phrases":"灵动\n克制","tag":"h2"}`, want: []string{"data-scramble", "灵动"}},
	{name: "statusbadgefx", typ: "core.statusbadgefx", props: `{"variant":"faceid","label":"已识别","subLabel":"点击切换","active":true}`, want: []string{"sky-statusbadgefx", "data-statusbadgefx", "已识别"}},
	{name: "voicepulse", typ: "core.voicepulse", props: `{"title":"实时语音","activeText":"拾音中","pausedText":"已暂停","autoActive":true}`, want: []string{"sky-voicepulse", "data-voicepulse", "实时语音"}},
}

func TestComponentTemplateFieldContract(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("NewEmbeddedComponentSet: %v", err)
	}
	checker := jettest.New(set)
	owned := map[string]bool{}
	for _, name := range core.OwnedTemplateNames() {
		owned[name] = true
	}
	constructed := map[string]bool{}
	for _, fixture := range templateFieldFixtures {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			page := frontendPage(t, "["+fixtureDoc(fixture)+"]")
			node := page.Root[0]
			ctx := fieldContractContext()
			if fixture.mutate != nil {
				fixture.mutate(ctx)
			}
			view, verr := NodeViewOf(node, true, ctx)
			if verr != nil {
				t.Fatalf("构建视图失败: %v", verr)
			}
			if view == nil || !owned[view.Template] {
				t.Fatalf("夹具未进入属主模板（占位不计覆盖）：%+v", view)
			}
			var related []string
			switch view.Template {
			case "form":
				related = []string{"ui/checkbox.html", "ui/select.html", "ui/textarea.html"}
			case "button", "card", "gallery", "image", "infobox":
				related = []string{"ui/image_loading.html"}
			case "user_forms_widget":
				related = []string{"ui/checkbox.html"}
			}
			if err := checker.Check(view.Template, jettest.GoValue(view, "V", "Props"), related...); err != nil {
				t.Fatal(err)
			}

			html, xerr := executeComponentTemplate(t, set, view)
			if xerr != nil {
				t.Fatalf("直接执行组件模板失败（字段契约错误）: %v", xerr)
			}
			for _, want := range fixture.want {
				if !strings.Contains(html, want) {
					t.Fatalf("分支未按预期执行：缺少 %q\n%s", want, html)
				}
			}
			for _, bad := range fixture.reject {
				if strings.Contains(html, bad) {
					t.Fatalf("分支未按预期关闭：不应出现 %q\n%s", bad, html)
				}
			}
			for _, c := range fixture.counts {
				if got := strings.Count(html, c.sub); got != c.n {
					t.Fatalf("片段 %q 出现 %d 次，期望 %d 次\n%s", c.sub, got, c.n, html)
				}
			}
			constructed[fixture.typ] = true
		})
	}
	for _, name := range core.Types() {
		if !constructed[name] {
			t.Errorf("注册组件 %s 没有实际视图的静态检查及执行夹具", name)
		}
	}
	for _, name := range core.OwnedTemplateNames() {
		if !checker.Parsed["/"+name+".html"] {
			t.Errorf("属主模板 %s 未被生产组件入口或静态 include 覆盖", name)
		}
	}
	controls, err := fs.Glob(ui.TemplatesFS(), "ui/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(controls, "_nodewrap", "_node_render_failure", "incomplete", "_placeholder") {
		if err := checker.Check(name, jettest.GoValue(&core.NodeView{})); err != nil {
			t.Error(err)
		}
	}
	t.Logf("组件真实上下文 %d/%d，属主模板 %d，解析入口 %d，含已确认成员的模板 %d，含动态边界的模板 %v",
		len(constructed), len(core.Types()), len(owned), len(checker.Parsed), len(checker.Checked), slices.Sorted(maps.Keys(checker.Dynamic)))
}

func executeComponentTemplate(t *testing.T, set *jet.Set, view *core.NodeView) (string, error) {
	t.Helper()
	tpl, err := set.GetTemplate(view.Template)
	if err != nil {
		return "", err
	}
	// 组件模板经 t 取词（真实渲染由 pkg/builder/jetview.go 注入），
	// 这里直接执行模板，按缺词语义喂兜底文案。
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var out strings.Builder
	if err := tpl.Execute(&out, vars, view); err != nil {
		return "", err
	}
	return out.String(), nil
}

func TestComponentTemplateFieldContractRejectsTypo(t *testing.T) {
	original, ok := core.OwnedTemplate("heading")
	if !ok {
		t.Fatal("heading 模板未注册")
	}
	page := frontendPage(t, `[{"id":"h1","type":"core.heading","props":{"text":"标题","highlightColor":"#fff"}}]`)
	view, err := NodeViewOf(page.Root[0], true, fieldContractContext())
	if err != nil {
		t.Fatalf("构建 heading 视图: %v", err)
	}

	loader := jet.NewInMemLoader()
	loader.Set("heading", original)
	loader.Set("heading_bad_plain", strings.Replace(original, ".V.Subtitle", ".V.NoSuchSubtitle", 1))
	loader.Set("heading_bad_exclusive", strings.ReplaceAll(original, ".V.Highlight", ".V.NoSuchHighlight"))
	badSet := jet.NewSet(loader)

	if _, xerr := executeComponentTemplate(t, badSet, &core.NodeView{Template: "heading", V: view.V}); xerr != nil {
		t.Fatalf("原模板执行失败: %v", xerr)
	}
	for _, name := range []string{"heading_bad_plain", "heading_bad_exclusive"} {
		bad := &core.NodeView{Template: name, V: view.V}
		_, xerr := executeComponentTemplate(t, badSet, bad)
		if xerr == nil {
			t.Fatalf("%s 的字段拼写错误未被捕获", name)
		}
		want := "NoSuchSubtitle"
		if name == "heading_bad_exclusive" {
			want = "NoSuchHighlight"
		}
		if !strings.Contains(xerr.Error(), want) {
			t.Fatalf("错误未指向字段 %s: %v", want, xerr)
		}
	}
}
