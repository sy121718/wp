package productlist

import (
	"cmp"
	"fmt"
	json "go_wp/pkg/jsonx"
	"slices"
	"strconv"
	"strings"
	"time"

	"go_wp/internal/builder/commerceport"
	"go_wp/internal/builder/productkit"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/pagination"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type CardView struct {
	ID       string
	TitleTag string

	HasImage       bool
	ImageURL       string
	ImageSrcset    string
	ImageSizes     string
	ImageWidth     int
	ImageHeight    int
	SecondImageURL string
	HasSecondImage bool
	ImageAlt       string

	Brand    string
	HasBrand bool

	HasTitle bool
	Title    string
	Href     string

	HasPrice        bool
	Price           string
	HasComparePrice bool
	ComparePrice    string

	HasDiscount     bool
	DiscountPercent string

	Tags []string

	// IsNew 为真表示新品标命中（由集合输出的 isNew 字段给出，服务端按工程设置计算）。
	IsNew bool
}

type View struct {
	Cards []CardView

	Empty     bool
	EmptyText string

	List bool

	Page     int
	PageSize int

	HasPrev bool
	HasNext bool

	FetchedTotal int

	FilterOptions core.CollectionFilterOptions

	ShowCategories bool
	ShowBrands     bool
	ShowTags       bool
	ShowAttributes bool
	ShowSort       bool
	ShowPageSize   bool
	ShowColumns    bool
	ShowOnSale     bool

	// CatalogMode 为真时不渲染价格（目录模式整站只展示商品）。
	CatalogMode bool

	HasRatingSection bool
	RatingOptions    []ControlOption

	HasPriceSection bool
	PriceOptions    []ControlOption
	ShowPriceSlider bool

	PriceBoundMin string
	PriceBoundMax string

	PriceFromValue string
	PriceToValue   string

	PriceFormAction string

	FilterSections  []FilterSection
	SortOptions     []ControlOption
	PageSizeOptions []ControlOption
	ColumnOptions   []ControlOption
	OnSaleOptions   []ControlOption

	PrevPage int
	NextPage int

	HasPager bool

	PrevLink ControlOption
	NextLink ControlOption

	TotalPages int

	PageItems []ControlOption

	Gaps []bool

	// 双模式与布局：静态录入不走集合解析器，轮播与分页网格复用同一批卡片。
	DataMode   string
	Carousel   bool
	TotalItems int

	DataQuery         string
	DataURL           string
	Currency          string
	TitleTag          string
	ImageField        string
	ImageAltField     string
	TitleField        string
	PriceField        string
	ComparePriceField string
	TagsField         string
	LinkField         string
	LinkPrefix        string
	CategorySingle    bool

	PushQuery string

	HasListPageLink   bool
	ListPageLinkHref  string
	ListPageLinkText  string
	ListPageNewTab    bool
	ShowDiscountBadge bool

	// QuickView 开启卡片快速预览弹窗；QuickViewLabel 为空时模板取词兜底。
	QuickView      bool
	QuickViewLabel string
}

func collectionFilterOptionsProvider(ctx *core.RenderContext) (core.CollectionFilterOptionsProvider, bool) {
	if ctx == nil {
		return nil, false
	}
	if productDS, ok := commerceport.ProductOf(ctx); ok && productDS != nil {
		if provider, ok := productDS.(core.CollectionFilterOptionsProvider); ok {
			return provider, true
		}
	}
	if ctx.Collection != nil {
		if provider, ok := ctx.Collection.(core.CollectionFilterOptionsProvider); ok {
			return provider, true
		}
	}
	return nil, false
}

func toolbarWanted(p *Props, name string) bool {
	for _, item := range splitList(p.Toolbar) {
		if item == name {
			return true
		}
	}
	return false
}

func IsCollection(_ *Props) bool { return true }

func (p *Props) withArchiveFilter(ctx *core.RenderContext) *Props {
	if p == nil || ctx == nil || strings.TrimSpace(p.FilterFromArchive) != "on" {
		return nil
	}
	entityType, entityID := ctx.ArchiveEntity()
	if entityID == "" {
		return nil
	}
	clone := *p
	switch entityType {
	case "category", "product_category":
		clone.FilterCategoryID = entityID
	case "brand", "product_brand":
		clone.FilterBrandID = entityID
	case "tag", "product_tag":
		clone.FilterTagIDs = entityID
	default:
		return nil
	}
	return &clone
}

func parseContextIDTokens(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
			var out []string
			seen := map[string]bool{}
			for _, item := range arr {
				v := strings.TrimSpace(item)
				if v != "" && !seen[v] {
					seen[v] = true
					out = append(out, v)
				}
			}
			return out
		}
	}
	return splitList(trimmed)
}

func resolveCurrentProductID(ctx *core.RenderContext) string {
	if ctx == nil {
		return ""
	}
	if ctx.Content != nil {
		if id, err := ctx.Content.ResolveString("product.id"); err == nil && strings.TrimSpace(id) != "" {
			return strings.TrimSpace(id)
		}
	}
	if typ, id := ctx.ArchiveEntity(); typ == "product" && strings.TrimSpace(id) != "" {
		return strings.TrimSpace(id)
	}
	return ""
}

func resolveCurrentProductCategories(ctx *core.RenderContext) []string {
	if ctx == nil || ctx.Content == nil {
		return nil
	}
	raw, err := ctx.Content.ResolveString("product.categoryIds")
	if err != nil {
		return nil
	}
	return parseContextIDTokens(raw)
}

func (p *Props) withCurrentContext(ctx *core.RenderContext) (resolved *Props, excludeID string, relatedCurrent bool) {
	resolved = p
	if p == nil {
		return p, "", false
	}
	relatedCurrent = strings.TrimSpace(p.RelatedTo) == "current"
	catCurrent := strings.TrimSpace(p.FilterCategoryID) == "current"
	if !relatedCurrent && !catCurrent {
		return p, "", false
	}
	excludeID = resolveCurrentProductID(ctx)
	if !catCurrent {
		return p, excludeID, true
	}
	clone := *p
	clone.FilterCategoryID = ""
	if cats := resolveCurrentProductCategories(ctx); len(cats) > 0 && strings.TrimSpace(clone.FilterCategoryIDs) == "" {
		clone.FilterCategoryIDs = strings.Join(cats, ",")
	}
	return &clone, excludeID, relatedCurrent
}

func excludeProductByID(items []map[string]any, excludeID string) []map[string]any {
	id := strings.TrimSpace(excludeID)
	if id == "" || len(items) == 0 {
		return items
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(core.ItemFieldText(item, "id")), id) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func BuildView(node *core.Node, p *Props, ctx *core.RenderContext) (View, error) {
	if effectiveDataMode(p) == DataModeStatic {
		return buildStaticView(node, p, ctx)
	}
	source := effectiveSource(p)
	if source == "" {

		return View{Empty: true, EmptyText: effectiveEmptyText(p), List: effectiveLayout(p) == LayoutList},
			nil
	}
	if ctx == nil || ctx.Collection == nil {
		return View{}, fmt.Errorf("节点 %s: 编译上下文缺少集合解析器（无法解析商品集合 %s）", node.ID, source)
	}

	if merged := p.withArchiveFilter(ctx); merged != nil {
		p = merged
	}
	p, excludeID, relatedCurrent := p.withCurrentContext(ctx)
	filter := collectionFilter(p)
	if relatedCurrent && excludeID != "" {
		if filter == nil {
			filter = map[string]string{}
		}
		filter[filterKeyRelatedTo] = excludeID
	}
	page, pageSize := EffectivePage(p), EffectivePageSize(p)

	pagedFetch := pageSize > 0 && page > 1
	var items []map[string]any

	total := 0
	var err error
	if pagedFetch {
		items, total, err = resolveProductsPage(ctx, source, filter, pagination.PageOffset(page, pageSize), pageSize)
	} else {
		items, err = resolveProducts(ctx, source, filter)
	}
	if err != nil {
		return View{}, fmt.Errorf("节点 %s: 商品集合解析失败: %w", node.ID, err)
	}
	if relatedCurrent && len(excludeProductByID(items, excludeID)) == 0 {
		if cats := resolveCurrentProductCategories(ctx); len(cats) > 0 {
			fallbackProps := *p
			fallbackProps.FilterCategoryID = ""
			fallbackProps.FilterCategoryIDs = strings.Join(cats, ",")
			fallbackFilter := collectionFilter(&fallbackProps)
			if pagedFetch {
				items, total, err = resolveProductsPage(ctx, source, fallbackFilter, pagination.PageOffset(page, pageSize), pageSize)
			} else {
				items, err = resolveProducts(ctx, source, fallbackFilter)
			}
			if err != nil {
				return View{}, fmt.Errorf("节点 %s: 商品集合解析失败: %w", node.ID, err)
			}
		}
	}
	if excludeID != "" {
		items = excludeProductByID(items, excludeID)
	}
	sortItems(items, effectiveOrder(p))
	fetched := len(items)
	if !pagedFetch {
		if limit := effectiveLimit(p); len(items) > limit {
			items = items[:limit]
		}

		if pageSize > 0 {
			start := pagination.PageOffset(page, pageSize)
			switch {
			case start >= fetched:
				items = items[:0]
			default:
				items = items[start:]
				if len(items) > pageSize {
					items = items[:pageSize]
				}
			}
		}
	}

	lc := newLinkContext(node.ID, p, ctx)

	view := View{
		Cards:             make([]CardView, 0, len(items)),
		Empty:             len(items) == 0 && page <= 1,
		EmptyText:         effectiveEmptyText(p),
		List:              effectiveLayout(p) == LayoutList,
		Carousel:          effectiveLayout(p) == LayoutCarousel,
		ShowDiscountBadge: p != nil && p.ShowDiscountBadge,
		QuickView:         p != nil && p.QuickView,
		QuickViewLabel:    strings.TrimSpace(p.QuickViewLabel),
		Page:              page,
		PageSize:          pageSize,
		FetchedTotal:      fetched,
	}

	if pageSize > 0 {
		view.HasPrev = page > 1

		if total > 0 {
			view.HasNext = page*pageSize < total
		} else {
			view.HasNext = page*pageSize < fetched
		}
		view.HasPager = true
		if view.HasPrev {
			view.PrevPage = page - 1
			view.PrevLink = controlOption(lc, "上一页", false, pageOverride(view.PrevPage))
		}
		if view.HasNext {
			view.NextPage = page + 1
			view.NextLink = controlOption(lc, "下一页", false, pageOverride(view.NextPage))
		}

		if total > 0 {
			view.TotalPages = pagination.NewPage(int64(total), page, pageSize).Pages
			view.PageItems, view.Gaps = pageItems(lc, page, view.TotalPages)
		}
	}
	for _, item := range items {
		view.Cards = append(view.Cards, cardViewOf(p, item, ctx.ResolveSiteLink, ctx.AssetProbe))
	}

	view.DataQuery = lc.instanceQuery
	view.DataURL = catalogPath + "?" + lc.instanceQuery
	view.Currency, view.TitleTag = effectiveCurrency(p), effectiveTitleTag(p)
	view.CategorySingle = p.CategoryMulti == "off"
	view.CatalogMode = commerceport.CommerceOf(ctx).CatalogMode
	view.ImageField, view.ImageAltField, view.TitleField = p.ImageField, p.ImageAltField, p.TitleField
	view.PriceField, view.ComparePriceField, view.TagsField = p.PriceField, p.ComparePriceField, p.TagsField
	view.LinkField, view.LinkPrefix = p.LinkField, productkit.LocalizePrefix(p.LinkPrefix, ctx.ResolveSiteLink)
	view.PushQuery = lc.pushQuery
	if _, configured := node.Actions["list"]; configured {
		action, err := ctx.ResolveAction(node, "list")
		if err != nil {
			return View{}, err
		}
		view.HasListPageLink, view.ListPageLinkHref = action.URL != "", action.URL
		view.ListPageLinkText = effectiveListPageLinkText(p)
		view.ListPageNewTab = action.NewTab
	}

	if provider, ok := collectionFilterOptionsProvider(ctx); ok && len(splitList(p.Filters)) > 0 {
		if options, oerr := provider.CollectionFilterOptions(ctx.Context, source, ctx.ProjectID); oerr == nil {
			view.FilterOptions = options
		}
	}
	view.FilterSections = buildFilterSections(p, ctx, lc, &view)
	if toolbarWanted(p, "sort") {
		view.SortOptions = buildSortOptions(p, lc, &view)
	}
	if view.HasPager && toolbarWanted(p, "pageSize") {
		view.PageSizeOptions = buildPageSizeOptions(p, lc, &view)
	}
	if toolbarWanted(p, "columns") {
		view.ColumnOptions = buildColumnOptions(p, lc, &view)
	}
	if toolbarWanted(p, "onSale") {
		view.OnSaleOptions = buildOnSaleOptions(p, lc, &view)
	}
	buildPriceSection(p, lc, &view)
	buildRatingSection(p, lc, &view)
	return view, nil
}

// buildStaticView 把手工条目直接映射成卡片，不查集合源也不读内容解析器；
// 页码、每页条数、总数都来自 props（静态录入），分页在构建期切好。
func buildStaticView(node *core.Node, p *Props, ctx *core.RenderContext) (View, error) {
	view := View{
		EmptyText:         effectiveEmptyText(p),
		List:              effectiveLayout(p) == LayoutList,
		Currency:          effectiveCurrency(p),
		TitleTag:          effectiveTitleTag(p),
		Carousel:          effectiveLayout(p) == LayoutCarousel,
		ShowDiscountBadge: p != nil && p.ShowDiscountBadge,
		QuickView:         p != nil && p.QuickView,
		QuickViewLabel:    strings.TrimSpace(p.QuickViewLabel),
		DataMode:          DataModeStatic,
	}
	var siteLink func(string) string
	if ctx != nil {
		siteLink = ctx.ResolveSiteLink
	}
	items := make([]map[string]any, 0, len(p.StaticItems))
	for _, entry := range p.StaticItems {
		items = append(items, map[string]any{
			"id":           entry.Link,
			"name":         entry.Title,
			"images":       entry.Image,
			"hoverImage":   entry.HoverImage,
			"imageAlt":     entry.ImageAlt,
			"brandName":    entry.Brand,
			"priceRange":   entry.Price,
			"comparePrice": entry.ComparePrice,
			"tags":         entry.Tags,
			"url":          entry.Link,
		})
	}
	sortItems(items, effectiveOrder(p))
	view.Page = EffectivePage(p)
	view.PageSize = EffectivePageSize(p)
	view.TotalItems = len(items)
	if view.PageSize > 0 {
		view.TotalPages = pagination.NewPage(int64(len(items)), view.Page, view.PageSize).Pages
		start := pagination.PageOffset(view.Page, view.PageSize)
		if start >= len(items) {
			items = nil
		} else {
			items = items[start:]
			if len(items) > view.PageSize {
				items = items[:view.PageSize]
			}
		}
		view.HasPager = view.TotalPages > 1 && !view.Carousel
		view.HasPrev = view.Page > 1
		view.HasNext = view.Page < view.TotalPages
		if view.HasPrev {
			view.PrevPage = view.Page - 1
		}
		if view.HasNext {
			view.NextPage = view.Page + 1
		}
		view.PageItems = staticPageNumbers(view.Page, view.TotalPages)
	}
	view.Empty = len(items) == 0 && view.Page <= 1
	for _, item := range items {
		view.Cards = append(view.Cards, cardViewOf(p, item, siteLink, assetProbe(ctx)))
	}
	view.LinkPrefix = productkit.LocalizePrefix(p.LinkPrefix, siteLink)
	if ctx != nil {
		view.CatalogMode = commerceport.CommerceOf(ctx).CatalogMode
	}
	if node != nil {
		if _, configured := node.Actions["list"]; configured && ctx != nil {
			action, err := ctx.ResolveAction(node, "list")
			if err != nil {
				return View{}, err
			}
			view.HasListPageLink, view.ListPageLinkHref = action.URL != "", action.URL
			view.ListPageLinkText = effectiveListPageLinkText(p)
			view.ListPageNewTab = action.NewTab
		}
	}
	return view, nil
}

// staticPageNumbers 输出静态分页的完整页码，不需要后端总数也能翻页。
func staticPageNumbers(current, total int) []ControlOption {
	if total <= 1 {
		return nil
	}
	out := make([]ControlOption, 0, total)
	for n := 1; n <= total; n++ {
		page := strconv.Itoa(n)
		out = append(out, ControlOption{
			Label: page, Href: "?page=" + page, ActionQuery: "page=" + page,
			PushURL: "?page=" + page, Active: n == current,
		})
	}
	return out
}

func assetProbe(ctx *core.RenderContext) func(string) []core.AssetVariant {
	if ctx == nil {
		return nil
	}
	return ctx.AssetProbe
}

// productImageProbe 把媒体变体探测结果转成商品卡片的 srcset 与原始宽高。
func productImageProbe(probe func(string) []core.AssetVariant, url string) (srcset, sizes string, width, height int) {
	if probe == nil || url == "" {
		return "", "", 0, 0
	}
	refs := probe(url)
	if len(refs) == 0 {
		return "", "", 0, 0
	}
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		if ref.OriginalWidth > 0 && ref.OriginalHeight > 0 && width == 0 {
			width, height = ref.OriginalWidth, ref.OriginalHeight
		}
		if ref.Width > 0 && ref.Width > width {
			if width == 0 || ref.OriginalWidth == 0 {
				width, height = ref.Width, ref.Height
			}
		} else if width == 0 && ref.Width > 0 {
			width, height = ref.Width, ref.Height
		}
		if ref.URL == "" || ref.Width <= 0 {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %dw", ref.URL, ref.Width))
	}
	if len(parts) == 0 {
		return "", "", 0, 0
	}
	return strings.Join(parts, ", "), "(max-width: 640px) 100vw, 50vw", width, height
}

func cardViewOf(p *Props, item map[string]any, siteLink func(string) string, probes ...func(string) []core.AssetVariant) CardView {
	var probe func(string) []core.AssetVariant
	if len(probes) > 0 {
		probe = probes[0]
	}
	view := CardView{ID: itemField(item, "id"), TitleTag: effectiveTitleTag(p)}
	var rawImageAlt, rawTitle string

	var rawPrice, rawCompare string
	for _, s := range p.slotFields() {
		value := strings.TrimSpace(itemField(item, s.Field))
		if value == "" {
			continue
		}
		switch s.Slot {
		case slotImage:
			if url := productkit.FirstImageURL(value); url != "" {
				view.HasImage, view.ImageURL = true, url
			}
			if p != nil && p.HoverSecondImage {
				sec := productkit.SecondImageURL(value)
				if sec == "" {
					sec = productkit.FirstImageURL(itemField(item, "hoverImage"))
				}
				if sec != "" {
					view.HasSecondImage, view.SecondImageURL = true, sec
				}
			}
		case slotImageAlt:
			rawImageAlt = value
		case slotTitle:
			view.HasTitle, view.Title = true, value
			rawTitle = value
		case slotPrice:
			rawPrice = value
			view.HasPrice, view.Price = true, productkit.FormatPrice(effectiveCurrency(p), value)
		case slotComparePrice:
			rawCompare = value
			view.HasComparePrice, view.ComparePrice = true, productkit.FormatPrice(effectiveCurrency(p), value)
		case slotTags:
			view.Tags = productkit.ParseTagNames(value)
		case slotLink:

			view.Href = productkit.CardHref(productkit.LocalizePrefix(p.LinkPrefix, siteLink), value)
		}
	}

	if view.HasImage {
		view.ImageAlt = rawImageAlt
		if view.ImageAlt == "" {
			view.ImageAlt = rawTitle
		}
		view.ImageSrcset, view.ImageSizes, view.ImageWidth, view.ImageHeight = productImageProbe(probe, view.ImageURL)
	}

	if p != nil && p.ShowBrand {
		if b := strings.TrimSpace(itemField(item, "brandName")); b != "" {
			view.HasBrand, view.Brand = true, b
		}
	}

	if percent := productkit.DiscountPercent(rawPrice, rawCompare); percent > 0 {
		view.HasDiscount, view.DiscountPercent = true, "-"+strconv.Itoa(percent)+"%"
	}
	// 新品标：服务端按工程设置（新品标天数）在集合输出里写好 isNew=1，这里只读事实。
	view.IsNew = strings.TrimSpace(itemField(item, "isNew")) == "1"
	return view
}

func itemField(item map[string]any, field string) string {
	name := strings.TrimSpace(field)
	if name == "" {
		return ""
	}
	if _, tail, ok := strings.Cut(name, "."); ok {
		name = tail
	}
	return core.ItemFieldText(item, name)
}

func itemPrice(item map[string]any) (float64, bool) {
	return source.ItemFloat(item, source.ItemFieldMinPrice)
}

func itemRating(item map[string]any) (float64, bool) {
	return source.ItemFloat(item, source.ItemFieldRatingValue)
}

func sortItems(items []map[string]any, order string) {
	if order == OrderDefault || len(items) < 2 {
		return
	}
	if order == OrderRatingDesc {

		slices.SortStableFunc(items, func(a, b map[string]any) int {
			ra, aok := itemRating(a)
			rb, bok := itemRating(b)
			if aok != bok {
				if aok {
					return -1
				}
				return 1
			}
			if !aok {
				return 0
			}
			return cmp.Compare(rb, ra)
		})
		return
	}
	if order == OrderPriceAsc || order == OrderPriceDesc {

		slices.SortStableFunc(items, func(a, b map[string]any) int {
			pa, aok := itemPrice(a)
			pb, bok := itemPrice(b)
			if aok != bok {
				if aok {
					return -1
				}
				return 1
			}
			if !aok {
				return 0
			}
			if order == OrderPriceAsc {
				return cmp.Compare(pa, pb)
			}
			return cmp.Compare(pb, pa)
		})
		return
	}
	createdAt := func(item map[string]any) time.Time {
		t, _ := source.ItemTime(item, source.ItemFieldCreatedAt)
		return t
	}
	slices.SortStableFunc(items, func(a, b map[string]any) int {
		ta, tb := createdAt(a), createdAt(b)
		if order == OrderNewest {
			return tb.Compare(ta)
		}
		return ta.Compare(tb)
	})
}

func resolveProducts(ctx *core.RenderContext, source string, filter map[string]string) ([]map[string]any, error) {
	if productDS, ok := commerceport.ProductOf(ctx); ok && productDS != nil {
		return productDS.ResolveCollection(ctx.Context, source, filter)
	}
	return ctx.Collection.ResolveCollection(ctx.Context, source, filter)
}

func resolveProductsPage(ctx *core.RenderContext, source string, filter map[string]string, offset, limit int) ([]map[string]any, int, error) {
	q := core.CollectionQuery{Filter: filter, Offset: offset, Limit: limit}
	if productDS, ok := commerceport.ProductOf(ctx); ok && productDS != nil {
		if pager, ok := productDS.(core.CollectionPager); ok {
			page, err := pager.ResolveCollectionPage(ctx.Context, source, q)
			if err != nil {
				return nil, 0, err
			}
			total := page.Total
			if total < 0 {
				total = 0
			}
			return page.Items, total, nil
		}
		items, err := productDS.ResolveCollection(ctx.Context, source, filter)
		return items, 0, err
	}
	if pager, ok := ctx.Collection.(core.CollectionPager); ok {
		page, err := pager.ResolveCollectionPage(ctx.Context, source, q)
		if err != nil {
			return nil, 0, err
		}
		total := page.Total
		if total < 0 {
			total = 0
		}
		return page.Items, total, nil
	}
	items, err := ctx.Collection.ResolveCollection(ctx.Context, source, filter)
	return items, 0, err
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.DataURL == "" {
		return nil, nil
	}
	return []string{"data-site-read", "data-site-view", "data-site-catalog"}, nil
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	p, err := core.DecodeProps[Props](node.Props)
	if err != nil {
		return nil, fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
	}
	view, err := BuildView(node, &p, ctx)
	if err != nil {
		return nil, err
	}
	classes := core.AdvancedClasses(node, &p, ctx, CompileCSS)

	core.DeclareViewFeatures(&view, ctx)
	return &core.NodeView{
		Type:     Type,
		Template: "product_list",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
