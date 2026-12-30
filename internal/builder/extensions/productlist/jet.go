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
	Nodes    []*core.NodeView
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

	Subtitle     string
	OptionLabels []string
	Brand        string
	HasBrand     bool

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
	Stagger      bool
	Sample       bool
	CardTemplate []*core.NodeView
	CardFields   []CardField
	Cards        []CardView

	Empty     bool
	EmptyText string

	List bool

	Page     int
	PageSize int

	HasPrev bool
	HasNext bool

	FetchedTotal int

	FilterOptions  core.CollectionFilterOptions
	FilterPosition string
	FilterCollapse string

	ShowCategories bool
	ShowBrands     bool
	ShowTags       bool
	ShowAttributes bool
	DefaultToolbar bool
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

	ShowSearch      bool
	SearchValue     string
	SearchClearHref string
	ResetHref       string
	FormFields      []catalogFormField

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

	PageItems []catalogPageItem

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

	HasListPageLink                                  bool
	ListPageLinkHref                                 string
	ListPageLinkText                                 string
	ListPageNewTab                                   bool
	ShowDiscountBadge                                bool
	ShowSummary, ShowBrand, ShowOptions, HoverSecond bool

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

	picked, err := pickedProductIDs(p.PickedIDs)
	if err != nil {
		return View{}, fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	if len(picked) > 0 {
		// 仅向原集合请求指定且已发布的商品，站点投放和可见性仍由集合源判断。
		filter := map[string]string{"ids": strings.Join(picked, ","), filterKeyStatus: "published"}
		rows, _, err := resolveProducts(ctx, source, core.CollectionQuery{Filter: filter, Limit: len(picked)})
		if err != nil {
			return View{}, fmt.Errorf("节点 %s: 商品集合解析失败: %w", node.ID, err)
		}
		// 缺失的商品留空，不以其它结果补位，也不依赖解析器返回顺序。
		byID := make(map[string]map[string]any, len(rows))
		for _, row := range rows {
			byID[strings.ToLower(itemField(row, "id"))] = row
		}
		items := make([]map[string]any, 0, len(picked))
		for _, id := range picked {
			if row := byID[id]; row != nil {
				items = append(items, row)
			}
		}
		return buildCollectionCards(node, p, ctx, items, nil)
	}

	defaultToolbar := strings.TrimSpace(p.Toolbar) == "" && effectiveLayout(p) == LayoutPagedGrid
	controls := p.catalogControls()
	p = &controls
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

	query := core.CollectionQuery{
		Filter: filter, OrderBy: effectiveOrder(p),
		Offset: pagination.PageOffset(page, pageSize), Limit: pageSize,
	}
	items, total, err := resolveProducts(ctx, source, query)
	if err != nil {
		return View{}, fmt.Errorf("节点 %s: 商品集合解析失败: %w", node.ID, err)
	}
	if relatedCurrent && len(excludeProductByID(items, excludeID)) == 0 {
		if cats := resolveCurrentProductCategories(ctx); len(cats) > 0 {
			fallbackProps := *p
			fallbackProps.FilterCategoryID = ""
			fallbackProps.FilterCategoryIDs = strings.Join(cats, ",")
			query.Filter = collectionFilter(&fallbackProps)
			items, total, err = resolveProducts(ctx, source, query)
			if err != nil {
				return View{}, fmt.Errorf("节点 %s: 商品集合解析失败: %w", node.ID, err)
			}
		}
	}
	if excludeID != "" {
		items = excludeProductByID(items, excludeID)
	}
	fetched := len(items)
	if limit := effectiveLimit(p); pageSize == 0 && len(items) > limit {
		items = items[:limit]
	}

	lc := newLinkContext(node.ID, p, ctx)

	view, err := buildCollectionCards(node, p, ctx, items, &lc)
	if err != nil {
		return View{}, err
	}
	view.Page, view.PageSize, view.FetchedTotal = page, pageSize, fetched
	if pageSize > 0 {
		// 首屏即使只有一页，放宽筛选后也可能出现多页。
		view.HasPager = true
		view.setPager(lc, pagination.NewPage(int64(total), page, pageSize))
	}
	view.Empty = view.Empty && view.Page <= 1

	if provider, ok := collectionFilterOptionsProvider(ctx); ok && len(splitList(p.Filters)) > 0 {
		if options, oerr := provider.CollectionFilterOptions(ctx.Context, source, ctx.ProjectID); oerr == nil {
			view.FilterOptions = options
		}
	}
	view.FilterSections = buildFilterSections(p, lc, &view)
	view.DefaultToolbar = defaultToolbar
	if defaultToolbar || toolbarWanted(p, "sort") {
		view.SortOptions = buildSortOptions(p, lc, &view)
	}
	if view.HasPager && toolbarWanted(p, "pageSize") {
		view.PageSizeOptions = buildPageSizeOptions(p, lc, &view)
	}
	if !view.Carousel && toolbarWanted(p, "columns") {
		view.ColumnOptions = buildColumnOptions(p, lc, &view)
	}
	if toolbarWanted(p, "onSale") {
		view.OnSaleOptions = buildOnSaleOptions(p, lc, &view)
	}
	if !view.CatalogMode {
		buildPriceSection(p, lc, &view)
	}
	buildRatingSection(p, lc, &view)
	view.ShowSearch = toolbarWanted(p, "search")
	if view.HasPriceSection || view.HasRatingSection || len(view.FilterSections) > 0 {
		view.FilterPosition, view.FilterCollapse = p.FilterPosition, p.FilterCollapse
		if view.FilterPosition == "" {
			view.FilterPosition = "left"
		}
	}
	if view.ShowSearch || view.FilterPosition != "" || view.ShowSort || view.ShowPageSize || view.ShowColumns || view.ShowOnSale {
		// 重置只恢复作者的预设，不能附带访客搜索词、翻页或临时筛选。
		view.ResetHref = lc.pageURL + "?"
	}
	if view.ShowSearch || view.ShowPriceSlider {
		view.FormFields, view.SearchValue, view.SearchClearHref = lc.formFields()
	}
	return view, nil
}

func buildCollectionCards(node *core.Node, p *Props, ctx *core.RenderContext, items []map[string]any, lc *linkContext) (View, error) {
	view := View{
		Empty:             len(items) == 0,
		EmptyText:         effectiveEmptyText(p),
		List:              effectiveLayout(p) == LayoutList,
		Carousel:          effectiveLayout(p) == LayoutCarousel,
		ShowDiscountBadge: p != nil && p.ShowDiscountBadge,
		ShowSummary:       p != nil && p.showsSummary(),
		ShowBrand:         p != nil && p.ShowBrand,
		ShowOptions:       p != nil && p.ShowOptions,
		HoverSecond:       p != nil && p.HoverSecondImage,
		QuickView:         p.hasQuickView(),
		QuickViewLabel:    strings.TrimSpace(p.QuickViewLabel),
		Page:              1,
		FetchedTotal:      len(items),
	}

	// 手选结果没有目录查询入口，访客筛选、排序和分页不能替换作者指定的商品。
	if lc != nil {
		view.DataQuery = lc.instanceQuery
		view.DataURL = catalogPath + "?" + lc.instanceQuery
		view.PushQuery = lc.pushQuery
	}
	view.Currency, view.TitleTag = effectiveCurrency(p), effectiveTitleTag(p)
	view.CategorySingle = p.CategoryMulti == "off"
	view.CatalogMode = commerceport.CommerceOf(ctx).CatalogMode
	if err := view.renderCards(node, p, ctx, items); err != nil {
		return View{}, err
	}
	view.ImageField, view.ImageAltField, view.TitleField = p.ImageField, p.ImageAltField, p.TitleField
	view.PriceField, view.ComparePriceField, view.TagsField = p.PriceField, p.ComparePriceField, p.TagsField
	view.LinkField, view.LinkPrefix = p.LinkField, productkit.LocalizePrefix(p.LinkPrefix, ctx.ResolveSiteLink)
	if _, configured := node.Actions["list"]; configured {
		action, err := ctx.ResolveAction(node, "list")
		if err != nil {
			return View{}, err
		}
		view.HasListPageLink, view.ListPageLinkHref = action.URL != "", action.URL
		view.ListPageLinkText = effectiveListPageLinkText(p)
		view.ListPageNewTab = action.NewTab
	}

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
		ShowSummary:       p != nil && p.showsSummary(),
		ShowBrand:         p != nil && p.ShowBrand,
		ShowOptions:       p != nil && p.ShowOptions,
		HoverSecond:       p != nil && p.HoverSecondImage,
		QuickView:         p.hasQuickView(),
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
			"subtitle":     entry.Subtitle,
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
		pg := pagination.NewPage(int64(len(items)), view.Page, view.PageSize)
		view.HasPager = pg.HasPagination && !view.Carousel
		view.setPager(linkContext{}, pg)
		if pg.Start > 0 {
			items = items[pg.Start-1 : pg.End]
		}
	}
	view.Empty = len(items) == 0 && view.Page <= 1
	view.LinkPrefix = productkit.LocalizePrefix(p.LinkPrefix, siteLink)
	if ctx != nil {
		view.CatalogMode = commerceport.CommerceOf(ctx).CatalogMode
	}
	if err := view.renderCards(node, p, ctx, items); err != nil {
		return View{}, err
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

func (p *Props) hasQuickView() bool { return p != nil && (p.QuickView || p.CardSkin == "bar") }

func (p *Props) showsSummary() bool {
	return p.CardSkin == "journal" || p.CardSkin == "reveal"
}

// 只展示存在启用规格的首组属性值，按属性定义顺序排列。
func cardOptions(item map[string]any) []string {
	groups := productkit.ParseOptionGroups(itemField(item, "options"))
	if len(groups) == 0 {
		return nil
	}
	first := groups[0]
	enabled := map[string]bool{}
	for _, v := range productkit.ParseVariantOptions(itemField(item, "variants"), groups, "", "", "") {
		for _, c := range v.Choices {
			if c.Group == first.Key {
				enabled[c.Value] = true
			}
		}
	}
	var labels []string
	for _, v := range first.Values {
		if enabled[v.Key] && v.Label != "" {
			labels = append(labels, v.Label)
		}
	}
	return labels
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

	if p != nil && p.showsSummary() {
		view.Subtitle = itemField(item, "subtitle")
	}
	if p != nil && p.ShowOptions {
		view.OptionLabels = cardOptions(item)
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

func resolveProducts(ctx *core.RenderContext, source string, q core.CollectionQuery) ([]map[string]any, int, error) {
	resolver := ctx.Collection
	if productDS, ok := commerceport.ProductOf(ctx); ok && productDS != nil {
		resolver = productDS
	}
	// 首屏与后续页使用相同查询，先对全部结果排序，再按偏移取一页。
	if pager, ok := resolver.(core.CollectionPager); ok && q.Limit > 0 {
		page, err := pager.ResolveCollectionPage(ctx.Context, source, q)
		if err != nil {
			return nil, 0, err
		}
		return page.Items, max(0, page.Total), nil
	}
	items, err := resolver.ResolveCollection(ctx.Context, source, q.Filter)
	if err != nil {
		return nil, 0, err
	}
	// 仅提供整批取数的集合由本地切页。指定商品需先按原 ID 取交集再排回手选顺序。
	total := len(items)
	if q.Filter["ids"] != "" {
		return items, total, nil
	}
	if q.OrderBy != OrderDefault {
		items = slices.Clone(items)
		sortItems(items, q.OrderBy)
	}
	if q.Limit > 0 {
		start := min(q.Offset, total)
		items = items[start:min(start+q.Limit, total)]
	}
	return items, total, nil
}

func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.DataURL != "" {
		attrs = []string{"data-site-read", "data-site-view", "data-site-catalog"}
	}
	panel := v.FilterPosition != "" || v.ShowPageSize || v.ShowColumns || v.ShowOnSale
	if panel || v.ShowSort {
		classes = append(classes, "mobile-filter-sticky", "btn-ghost")
	}
	if panel {
		classes = append(classes, "mobile-filter-count", "mobile-filter-footer")
	}
	if panel || v.ShowSort || v.ShowSearch || v.QuickView {
		classes = append(classes, "btn")
	}
	if panel || v.QuickView && (v.DataURL != "" || len(v.Cards) != 0) {
		classes = append(classes, "btn-secondary")
	}
	if panel && v.DataURL != "" || v.ShowSearch || v.QuickView {
		classes = append(classes, "btn-primary")
	}
	if v.QuickView {
		if v.DataURL != "" || len(v.Cards) != 0 {
			attrs = append(attrs, "data-quick-view")
		}
		classes = append(classes, "btn-icon")
		if !panel && !v.ShowSort {
			classes = append(classes, "btn-ghost")
		}
	}
	if v.ShowSearch {
		classes = append(classes, "form-input")
	}
	if v.HasPager {
		classes = append(classes, "pagination-pages")
	}
	return attrs, classes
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
	view.Stagger = ctx.CompileItemStagger(node, p.Advanced.Interaction)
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
