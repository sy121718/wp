package articlelist

import (
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const (
	// 取全量时按内容模块的单次上限分页拉取（content 集合一次最多 100 条）。
	fetchChunkSize = 100
	// 翻页硬上限：避免集合源异常（Total 谎报）时把构建拖死。
	maxFetchPages = 50
)

type CardView struct {
	Stagger     bool
	MotionIndex int
	Nodes       []*core.NodeView
	Image       string
	Cover       core.ImageCandidates
	CoverSizes  string
	CoverHigh   bool
	Alt         string
	HasImage    bool
	ShowImage   bool
	Title       string
	Excerpt     string
	HasExcerpt  bool
	Href        string
	HasHref     bool

	Category      string
	HasCategory   bool
	Date          string
	HasDate       bool
	ShowDateBadge bool
	Author        string
	HasAuthor     bool
	ReadTime      string
	HasReadTime   bool
	HasMeta       bool

	// TitleTag 让共享片段自己决定标题层级，三路（网格/分页/轮播）用的是同一份 markup。
	TitleTag string

	// LinkText 是「阅读更多」文案：片段自包含，不再回读外层 View。
	LinkText string
}

// PageView 是页码条里的一格；当前页标记由 Go 侧算好，模板不做比较运算。
type PageView struct {
	Number int
	Active bool
}

// SlideView 是轮播里的一屏：一屏放一篇（与 DOM 契约一致，脚本按屏数算页数）。
type SlideView struct {
	Index int

	AnchorID string

	Card CardView
}

// DotItem 是轮播圆点：Goto 是页序号，脚本按它定位；Number 是给模板取词的 1 起序号。
type DotItem struct {
	Anchor string

	Goto int

	Number string
}

type View struct {
	Sample       bool
	Display      string
	GridTemplate string
	TitleTag     string
	Label        string
	Skin         string
	ShowMeta     bool
	Cards        []CardView
	Empty        bool
	EmptyText    string

	Categories   []string
	HasCatFilter bool

	// 分页（display=paged）
	Paged    bool
	PageSize int
	Pages    []PageView

	// 轮播（display=carousel）：字段与 core.imagecarousel 的 View 同名同义，
	// 模板据此输出完全相同的 DOM 契约，轮播脚本按 [data-imgcarousel] 直接接管。
	IsCarousel  bool
	InstanceID  string
	Effect      string
	Step        int
	Total       int
	HasAutoplay bool
	Autoplay    string
	Loop        bool
	ShowArrows  bool
	ShowDots    bool
	Slides      []SlideView
	Dots        []DotItem
	PrevIcon    string
	NextIcon    string
}

// DeclareFeatures 声明的触发特征必须与模板输出条件完全一致：
// 只有真的渲染了分页容器才声明分页脚本，只有真的输出轮播结构才声明轮播脚本。
// 三个分支互斥 —— 同一节点不会同时带上两套交互。
func (v View) DeclareFeatures() (attrs, classes []string) {
	if v.IsCarousel {
		attrs = []string{"data-imgcarousel", "data-imgcarousel-track", "data-effect", "data-step", "data-total"}
		if v.HasAutoplay {
			attrs = append(attrs, "data-autoplay")
		}
		if v.Loop {
			attrs = append(attrs, "data-loop")
		}
		if v.ShowArrows {
			attrs = append(attrs, "data-prev", "data-next")
		}
		return attrs, []string{"sky-ifc"}
	}
	if v.Paged {
		attrs = append(attrs, "data-sky-al-pager")
		classes = append(classes, "pagination-pages")
	}
	if v.HasCatFilter {
		attrs = append(attrs, "data-sky-al-filter")
	}
	return attrs, classes
}

func resolveCurrentArticleContext(p *Props, ctx *core.RenderContext) (filter map[string]string, extraExcluded []string) {
	filter = articleFilter(p)
	if ctx == nil {
		return filter, nil
	}
	isCurrentCat := filter != nil && strings.EqualFold(strings.TrimSpace(filter["category"]), "current")
	hasCurrentExclude := false
	for _, tok := range splitIDList(excludeOf(p)) {
		if tok == "current" {
			hasCurrentExclude = true
			break
		}
	}
	if isCurrentCat {
		delete(filter, "category")
		if ctx.Content != nil {
			if cat, err := ctx.Content.ResolveString("article.category"); err == nil && strings.TrimSpace(cat) != "" {
				filter["category"] = strings.TrimSpace(cat)
			}
		}
		if len(filter) == 0 && ctx != nil {
			if typ, id := ctx.ArchiveEntity(); typ == "article_category" && strings.TrimSpace(id) != "" {
				filter["categoryId"] = strings.TrimSpace(id)
			}
		}
		if len(filter) == 0 {
			filter = nil
		}
	}
	if isCurrentCat || hasCurrentExclude {
		if ctx.Content != nil {
			for _, f := range []string{"article.id", "article.slug"} {
				if v, err := ctx.Content.ResolveString(f); err == nil && strings.TrimSpace(v) != "" {
					extraExcluded = append(extraExcluded, strings.ToLower(strings.TrimSpace(v)))
				}
			}
		}
		if typ, id := ctx.ArchiveEntity(); typ == "article" && strings.TrimSpace(id) != "" {
			extraExcluded = append(extraExcluded, strings.ToLower(strings.TrimSpace(id)))
		}
	}
	return filter, extraExcluded
}

func BuildView(node *core.Node, p *Props, ctx *core.RenderContext) (View, error) {
	display := effectiveDisplay(p)
	v := View{
		Display:  display,
		TitleTag: effectiveTitleTag(p),
		Label:    effectiveLabel(p),
		Skin:     effectiveSkin(p),
		ShowMeta: effectiveShowMeta(p),
	}
	v.GridTemplate = gridTemplateColumns(display, effectiveColumns(p))

	items, err := articleItems(p, ctx, node)
	if err != nil {
		return View{}, err
	}
	if len(items) == 0 && ctx != nil && ctx.CanvasSlotFrames && node != nil && len(node.Children) > 0 {
		v.Sample = true
		for i := 1; i <= 3; i++ {
			items = append(items, map[string]any{"title": ctx.Text("wbCardArticle", "文章示例") + " " + strconv.Itoa(i), "excerpt": ctx.Text("wbCardSummary", "文章摘要"), "slug": "sample-" + strconv.Itoa(i)})
		}
	}
	if len(items) == 0 {
		v.Empty = true
		v.EmptyText = effectiveEmptyText(p)
		return v, nil
	}
	prefix := effectiveLinkPrefix(p)
	if ctx != nil {
		prefix = ctx.ResolveSiteLink(prefix)
	}
	prefix = strings.TrimSuffix(prefix, "/")
	showImage := effectiveShowImage(p) && v.Skin != SkinMinimal
	stagger := p != nil && ctx.CompileItemStagger(node, p.Advanced.Interaction)
	v.Cards = make([]CardView, 0, len(items))
	for i, item := range items {
		href := articleHref(item, prefix, p != nil && strings.TrimSpace(p.LinkPrefix) != "")
		if ctx != nil && !v.Sample && effectiveDataMode(p) != DataModeStatic {
			ctx.RecordL10nEntity("article", itemText(item, "id"))
		}
		card := buildCard(item, href, showImage, v.ShowMeta, v.TitleTag, v.Label)
		enrichCardExtras(&card, item, p)
		card.HasExcerpt = card.HasExcerpt && (p == nil || p.ShowExcerpt != "off")
		if node != nil && len(node.Children) > 0 {
			if ctx == nil {
				return View{}, fmt.Errorf("节点 %s: 卡片缺少编译上下文", node.ID)
			}
			fields := maps.Clone(item)
			if fields == nil {
				fields = map[string]any{}
			}
			fields["publishedAt"], fields["author"] = card.Date, card.Author
			if card.HasHref && core.IsSafeURL(card.Href) {
				fields["url"] = card.Href
			} else {
				delete(fields, "url")
			}
			card.Nodes, err = ctx.BuildItem(node, node.Children, i, "article", fields)
			if err != nil {
				return View{}, err
			}
		}
		card.Stagger, card.MotionIndex = stagger, i
		v.Cards = append(v.Cards, card)
	}
	if err := v.prepareCovers(p, ctx); err != nil {
		return View{}, fmt.Errorf("文章封面候选读取失败: %w", err)
	}
	if display == DisplayCarousel && ctx != nil {
		v.buildCarousel(node, p, ctx)
		return v, nil
	}
	v.populateCategoryFilter(p)
	v.Paged, v.PageSize, v.Pages = pagerView(p, len(v.Cards))
	if stagger && v.Paged && v.PageSize > 0 {
		for i := range v.Cards {
			v.Cards[i].MotionIndex = i % v.PageSize
		}
	}
	return v, nil
}

func articleItems(p *Props, ctx *core.RenderContext, node *core.Node) ([]map[string]any, error) {
	if effectiveDataMode(p) == DataModeStatic {
		items := make([]map[string]any, 0, len(p.StaticItems))
		for _, entry := range p.StaticItems {
			item := map[string]any{
				"title":         entry.Title,
				"slug":          entry.Slug,
				"featuredImage": entry.FeaturedImage,
				"excerpt":       entry.Excerpt,
				"category":      entry.Category,
				"date":          entry.Date,
				"author":        entry.Author,
			}
			items = append(items, item)
		}
		return items, nil
	}
	source := ""
	if p != nil {
		source = strings.TrimSpace(p.CollectionSource)
	}
	if source == "" {

		return nil, nil
	}

	if ctx == nil {
		return nil, fmt.Errorf("节点 %s: 编译上下文为空", node.ID)
	}
	if ctx.Collection == nil {
		return nil, fmt.Errorf("节点 %s: 编译上下文缺少内容数据源（无法解析集合 %s）", node.ID, source)
	}

	filter, extraExcluded := resolveCurrentArticleContext(p, ctx)
	limit := effectiveLimit(p)
	offset := effectiveOffset(p)
	picked := capKeys(splitIDList(pickedIDsOf(p)), maxPickList)
	excluded := splitIDList(excludeOf(p))
	excluded = append(excluded, extraExcluded...)
	excluded = capKeys(excluded, maxPickList)
	order := strings.TrimSpace(orderOf(p))

	// 指定文章、排除、最早优先都要看整份候选集：窗口化查询拿不到「后面的那条」。
	needAll := len(picked) > 0 || len(excluded) > 0 || order == OrderOldest

	var items []map[string]any
	if needAll {
		all, err := fetchAll(ctx, source, filter)
		if err != nil {
			return nil, fmt.Errorf("节点 %s: 集合解析失败: %w", node.ID, err)
		}
		if len(picked) > 0 {
			// 手选顺序优先：不看 OrderBy / Offset，超 limit 截断，找不到的直接跳过。
			items = pickOrdered(all, picked, excluded, limit)
		} else {
			items = excludeItems(all, excluded)
			sortArticles(items, order)
			items = windowItems(items, offset, limit)
		}
	} else {
		windowed, err := fetchWindow(ctx, source, filter, offset, limit)
		if err != nil {
			return nil, fmt.Errorf("节点 %s: 集合解析失败: %w", node.ID, err)
		}
		items = windowed
	}

	return items, nil
}

func enrichCardExtras(card *CardView, item map[string]any, p *Props) {
	if card == nil || p == nil {
		return
	}
	card.ShowDateBadge = p.ShowDateBadge && card.ShowImage && card.HasDate
	if p.ShowReadTime {
		mins := firstItemText(item, "readingMinutes")
		if mins == "" && card.Excerpt != "" {
			n := len([]rune(card.Excerpt))
			m := (n*4 + 299) / 300
			if m < 1 {
				m = 1
			}
			mins = strconv.Itoa(m)
		}
		if mins != "" {
			card.ReadTime = mins
			card.HasReadTime = true
			card.HasMeta = card.HasMeta || p.ShowMeta != "off"
		}
	}
}

func (v *View) populateCategoryFilter(p *Props) {
	if v == nil || p == nil || !p.ShowCategoryFilter {
		return
	}
	if v.Display != DisplayGrid && v.Display != DisplayList {
		return
	}
	seen := map[string]bool{}
	for _, c := range v.Cards {
		cat := strings.TrimSpace(c.Category)
		if cat == "" || seen[cat] {
			continue
		}
		seen[cat] = true
		v.Categories = append(v.Categories, cat)
	}
	if len(v.Categories) > 0 {
		v.HasCatFilter = true
	}
}

// buildCard 把一篇文章映射成卡片视图；网格 / 分页 / 轮播三路共用。
func buildCard(item map[string]any, href string, showImage, showMeta bool, titleTag, linkText string) CardView {
	title := itemText(item, "title")
	image := itemText(item, "featuredImage")
	excerpt := itemText(item, "excerpt")
	c := CardView{
		Image:      image,
		Alt:        title,
		HasImage:   strings.TrimSpace(image) != "",
		Title:      title,
		Excerpt:    excerpt,
		HasExcerpt: strings.TrimSpace(excerpt) != "",
		Href:       href,
		HasHref:    href != "",

		Category: firstItemText(item, "category"),
		Date:     firstItemText(item, "date", "publishedAt", "publishTime"),
		Author:   firstItemText(item, "author", "authorName"),

		TitleTag: titleTag,
		LinkText: linkText,
	}
	c.ShowImage = c.HasImage && showImage
	c.HasCategory = c.Category != ""
	c.HasDate = c.Date != ""
	c.HasAuthor = c.Author != ""
	c.HasMeta = showMeta && (c.HasCategory || c.HasDate || c.HasAuthor)
	return c
}

// buildCarousel 装配轮播视图：一屏一篇，页数与圆点按「每屏篇数 × 步长」算。
// 效果名与 DOM 属性全部照 core.imagecarousel 的契约，脚本按 [data-imgcarousel] 接管。
func (v *View) buildCarousel(node *core.Node, p *Props, ctx *core.RenderContext) {
	desktop, _, _, maxPV := resolvePerView(p)
	effect := effectOf(p)
	// 多篇同屏时 3D 单篇效果会各自位移：渲染按平移处理，用户选的值原样保留。
	if effectStackedOnly(effect) && maxPV > 1 {
		effect = EffectSlide
	}
	step := effectiveStep(p)

	v.IsCarousel = true
	v.InstanceID = ctx.DOMID(node.ID)
	v.Effect = effect
	v.Step = step
	v.Total = len(v.Cards)
	v.Loop = p != nil && p.Loop
	v.ShowArrows = p != nil && p.ShowArrows
	v.ShowDots = p != nil && p.ShowDots
	if p != nil && p.Autoplay > 0 {
		v.HasAutoplay = true
		v.Autoplay = strconv.FormatFloat(p.Autoplay, 'f', -1, 64)
	}

	v.Slides = make([]SlideView, 0, len(v.Cards))
	for i, c := range v.Cards {
		v.Slides = append(v.Slides, SlideView{
			Index: i,
			// 圆点是 <a href="#id"> 锚点：脚本没跑起来时也能跳到对应屏。
			AnchorID: "sky-al-slide-" + v.InstanceID + "-" + strconv.Itoa(i),
			Card:     c,
		})
	}
	if v.ShowDots && len(v.Slides) > 0 {
		pages := core.CarouselPageCount(len(v.Slides), desktop, step)
		v.Dots = make([]DotItem, 0, pages)
		for i := 0; i < pages; i++ {
			start := i * step
			if start > len(v.Slides)-1 {
				start = len(v.Slides) - 1
			}
			v.Dots = append(v.Dots, DotItem{Anchor: v.Slides[start].AnchorID, Goto: i, Number: strconv.Itoa(i + 1)})
		}
	}
	if v.ShowArrows {
		if svg, ok := core.IconSVGClass("chevron-left", "sky-imgcarousel-arrow-icon"); ok {
			v.PrevIcon = svg
		}
		if svg, ok := core.IconSVGClass("chevron-right", "sky-imgcarousel-arrow-icon"); ok {
			v.NextIcon = svg
		}
	}
}

func pickedIDsOf(p *Props) string {
	if p == nil {
		return ""
	}
	return p.PickedIDs
}

func excludeOf(p *Props) string {
	if p == nil {
		return ""
	}
	return p.Exclude
}

func orderOf(p *Props) string {
	if p == nil {
		return ""
	}
	return p.OrderBy
}

// articleFilter 把「分类」翻成集合过滤器；空值表示不过滤。
func articleFilter(p *Props) map[string]string {
	if p == nil {
		return nil
	}
	category := strings.TrimSpace(p.Category)
	if category == "" {
		return nil
	}
	return map[string]string{"category": category}
}

// fetchWindow 只取当前窗口（偏移 + 条数），集合源支持分页时下推给数据库。
func fetchWindow(ctx *core.RenderContext, source string, filter map[string]string, offset, limit int) ([]map[string]any, error) {
	if pager, ok := ctx.Collection.(core.CollectionPager); ok {
		page, err := pager.ResolveCollectionPage(ctx.Context, source, core.CollectionQuery{Filter: filter, Offset: offset, Limit: limit})
		if err != nil {
			return nil, err
		}
		return page.Items, nil
	}
	items, err := ctx.Collection.ResolveCollection(ctx.Context, source, filter)
	if err != nil {
		return nil, err
	}
	return windowItems(items, offset, limit), nil
}

// fetchAll 拉整份候选集；支持分页的集合源按块翻页，否则退回一次性解析。
func fetchAll(ctx *core.RenderContext, source string, filter map[string]string) ([]map[string]any, error) {
	pager, ok := ctx.Collection.(core.CollectionPager)
	if !ok {
		return ctx.Collection.ResolveCollection(ctx.Context, source, filter)
	}
	var all []map[string]any
	scanOffset := 0
	for i := 0; i < maxFetchPages; i++ {
		page, err := pager.ResolveCollectionPage(ctx.Context, source, core.CollectionQuery{Filter: filter, Offset: len(all), Limit: fetchChunkSize, ScanOffset: scanOffset})
		if err != nil {
			return nil, err
		}
		scanOffset = page.ScanOffset
		all = append(all, page.Items...)
		if len(page.Items) < fetchChunkSize {
			break
		}
		if page.Total >= 0 && len(all) >= page.Total {
			break
		}
	}
	return all, nil
}

func windowItems(items []map[string]any, offset, limit int) []map[string]any {
	if offset > 0 {
		if offset >= len(items) {
			return nil
		}
		items = items[offset:]
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

// itemKeys 返回一条数据可用于「指定 / 排除」匹配的键：id 与 slug 都算，统一小写。
func itemKeys(item map[string]any) []string {
	keys := make([]string, 0, 2)
	for _, field := range []string{"id", "slug"} {
		if v := strings.ToLower(strings.TrimSpace(itemText(item, field))); v != "" {
			keys = append(keys, v)
		}
	}
	return keys
}

func excludeItems(items []map[string]any, excluded []string) []map[string]any {
	if len(excluded) == 0 {
		return items
	}
	banned := make(map[string]bool, len(excluded))
	for _, key := range excluded {
		banned[key] = true
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		hit := false
		for _, key := range itemKeys(item) {
			if banned[key] {
				hit = true
				break
			}
		}
		if !hit {
			out = append(out, item)
		}
	}
	return out
}

// pickOrdered 按勾选顺序输出：重复键去重、命中排除的跳过、数据里找不到的跳过、超 limit 截断。
func pickOrdered(items []map[string]any, picked, excluded []string, limit int) []map[string]any {
	banned := make(map[string]bool, len(excluded))
	for _, key := range excluded {
		banned[key] = true
	}
	index := make(map[string]map[string]any, len(items))
	for _, item := range items {
		for _, key := range itemKeys(item) {
			if _, ok := index[key]; !ok {
				index[key] = item
			}
		}
	}
	out := make([]map[string]any, 0, len(picked))
	seen := make(map[string]bool, len(picked))
	for _, key := range picked {
		if banned[key] || seen[key] {
			continue
		}
		item, ok := index[key]
		if !ok {
			continue
		}
		seen[key] = true
		out = append(out, item)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// pagerView 决定是否输出页码条：只有真的分出一页以上才输出，单页不显示空页码条。
func pagerView(p *Props, cardCount int) (bool, int, []PageView) {
	if effectiveDisplay(p) != DisplayPaged {
		return false, 0, nil
	}
	size := effectivePageSize(p)
	if size <= 0 || cardCount <= size {
		return false, size, nil
	}
	count := (cardCount + size - 1) / size
	pages := make([]PageView, 0, count)
	for i := 1; i <= count; i++ {
		pages = append(pages, PageView{Number: i, Active: i == 1})
	}
	return true, size, pages
}

func itemText(item map[string]any, field string) string {
	if item == nil {
		return ""
	}
	return itemTextAny(item[field])
}

// firstItemText 依次取第一个非空字段，用于「日期/作者」这类可选元信息。
func firstItemText(item map[string]any, fields ...string) string {
	if item == nil {
		return ""
	}
	for _, field := range fields {
		if v := strings.TrimSpace(itemText(item, field)); v != "" {
			return v
		}
	}
	return ""
}

// itemTextAny 把集合里的标量/数组/对象字段收敛成一个展示字符串（数组取首个非空项）。
func itemTextAny(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []string:
		for _, e := range t {
			if s := strings.TrimSpace(e); s != "" {
				return s
			}
		}
		return ""
	case []any:
		for _, e := range t {
			if s := strings.TrimSpace(itemTextAny(e)); s != "" {
				return s
			}
		}
		return ""
	case map[string]any:
		for _, key := range []string{"name", "title", "label", "value"} {
			if s := strings.TrimSpace(itemTextAny(t[key])); s != "" {
				return s
			}
		}
		return ""
	default:
		return fmt.Sprintf("%v", t)
	}
}

func sortArticles(items []map[string]any, order string) {
	switch order {
	case OrderOldest:
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	case OrderNewest, "", OrderCustom:

	default:

	}
}

func effectiveLabel(p *Props) string {
	if p != nil {
		return strings.TrimSpace(p.Label)
	}
	return ""
}

// 数据源中的 url 已含站点语言和实际栏目层级。仅作者指定前缀或未提供 url 的静态数据沿用 slug。
func articleHref(item map[string]any, prefix string, explicitPrefix bool) string {
	href := strings.TrimSpace(itemText(item, "url"))
	if _, provided := item["url"]; explicitPrefix || !provided {
		slug := strings.TrimSpace(itemText(item, "slug"))
		if slug == "" {
			return ""
		}
		href = prefix + articleHrefPath(slug)
	}
	if core.IsSafeURL(href) {
		return href
	}
	// 中文路径按 URL 规则编码后仍经过同一套链接白名单，拒绝协议相对和脚本地址。
	if parsed, err := url.Parse(href); err == nil {
		if encoded := parsed.String(); core.IsSafeURL(encoded) {
			return encoded
		}
	}
	return ""
}

// articleHrefPath 保证 slug 以单个斜杠开头；空 slug 交给 HasHref 拦。
func articleHrefPath(slug string) string {
	if slug == "" || strings.HasPrefix(slug, "/") {
		return slug
	}
	return "/" + slug
}

func effectiveLinkPrefix(p *Props) string {
	if p == nil {
		return "/"
	}
	if t := strings.TrimSpace(p.LinkPrefix); t != "" {
		return t
	}
	return "/"
}

func effectiveEmptyText(p *Props) string {
	if p != nil {
		return strings.TrimSpace(p.EmptyText)
	}
	return ""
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
		Template: "article_list",
		NodeID:   node.ID,
		Classes:  strings.Join(classes, " "),
		TopLevel: topLevel,
		Props:    p,
		V:        view,
	}, nil
}
