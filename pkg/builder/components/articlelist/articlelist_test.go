package articlelist

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
)

func alCSSFor(p *Props) string {
	var b core.CSSBuckets
	CompileCSS("t", p, &b)
	return b.String()
}

func alNodeOf(t *testing.T, p *Props) *core.Node {
	t.Helper()
	n := &core.Node{ID: "al1", Type: Type}
	if p != nil {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		n.Props = raw
	}
	return n
}

func alBuild(t *testing.T, p *Props, col core.CollectionResolver) View {
	t.Helper()
	v, err := BuildView(alNodeOf(t, p), p, &core.RenderContext{Collection: col})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	return v
}

func alTitles(v View) []string {
	out := make([]string, 0, len(v.Cards))
	for _, c := range v.Cards {
		out = append(out, c.Title)
	}
	return out
}

func TestArticleListCSSContract(t *testing.T) {
	out := alCSSFor(&Props{})
	for _, want := range []string{
		".sky-c-t {",

		"grid-template-columns: var(--sky-al-cols, repeat(3, minmax(0, 1fr)))",

		"@media (max-width: 767px)",
		"grid-template-columns: 1fr",

		"background: var(--sky-c-surface, #fff)",
		"border: var(--sky-border-width, 1px) solid var(--sky-c-border, #e5e7eb)",
		"color: var(--sky-c-text, #111827)",
		"color: var(--sky-c-text-mute, #6b7280)",
		"color: var(--sky-c-primary, #2563eb)",
		"background: var(--sky-c-bg-soft, #f4f5f6)",

		".sky-article-list-card[hidden] {",
		"aspect-ratio: 16 / 9",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "{{") || strings.Contains(out, "&") {
		t.Errorf("产物里有未展开的占位或未替换的作用域前缀:\n%s", out)
	}
}

func TestArticleListCSSListVariant(t *testing.T) {
	list := alCSSFor(&Props{Display: DisplayList})
	if !strings.Contains(list, "flex-direction: row") {
		t.Errorf("列表布局缺少左图右文规则:\n%s", list)
	}
	if !strings.Contains(list, "flex: 0 0 min(100%, 220px)") {
		t.Errorf("列表布局图片列应定宽并按视口封顶:\n%s", list)
	}
	grid := alCSSFor(&Props{Display: DisplayGrid})
	if strings.Contains(grid, "flex-direction: row") {
		t.Errorf("网格布局不该输出列表段:\n%s", grid)
	}
}

func TestArticleListCSSExcerptClamp(t *testing.T) {
	if out := alCSSFor(&Props{ExcerptLines: 0}); strings.Contains(out, "-webkit-line-clamp") {
		t.Errorf("行数 0 不该输出截断段:\n%s", out)
	}
	out := alCSSFor(&Props{ExcerptLines: 2})
	if !strings.Contains(out, "-webkit-line-clamp: 2") {
		t.Errorf("行数 2 的截断声明缺失:\n%s", out)
	}
}

// TestArticleListSkinCSS 守四种博客设计：每种皮肤只覆盖差异部分，且触屏必须有等价形态。
func TestArticleListSkinCSS(t *testing.T) {
	base := alCSSFor(&Props{})
	for _, absent := range []string{"transform: scale(1.05)", "min-height: 17rem", "border-radius: 0"} {
		if strings.Contains(base, absent) {
			t.Errorf("默认皮肤不该输出其他皮肤的 %q:\n%s", absent, base)
		}
	}

	hover := alCSSFor(&Props{Skin: SkinHover})
	for _, want := range []string{"@media (hover: hover)", "transform: scale(1.05)", "@media (hover: none)"} {
		if !strings.Contains(hover, want) {
			t.Errorf("悬停放大皮肤缺少 %q:\n%s", want, hover)
		}
	}

	overlay := alCSSFor(&Props{Skin: SkinOverlay})
	for _, want := range []string{"position: absolute", "linear-gradient", ".sky-article-list-card.is-plain"} {
		if !strings.Contains(overlay, want) {
			t.Errorf("图文叠加皮肤缺少 %q:\n%s", want, overlay)
		}
	}

	minimal := alCSSFor(&Props{Skin: SkinMinimal})
	for _, want := range []string{"border-top:", "border-radius: 0"} {
		if !strings.Contains(minimal, want) {
			t.Errorf("极简皮肤缺少 %q:\n%s", want, minimal)
		}
	}
	if strings.Contains(minimal, "flex-direction: row") {
		t.Errorf("极简皮肤不该带列表布局:\n%s", minimal)
	}
}

// TestArticleListImageSizeCSS 图片尺寸只影响展示框：公开产物没有缩放端点，改的是比例与裁切。
func TestArticleListImageSizeCSS(t *testing.T) {
	cases := []struct {
		size string
		want string
	}{
		{"thumbnail", "aspect-ratio: 1 / 1"},
		{"medium", "aspect-ratio: 4 / 3"},
		{"large", "aspect-ratio: 16 / 9"},
	}
	for _, c := range cases {
		if out := alCSSFor(&Props{ImageSize: c.size}); !strings.Contains(out, c.want) {
			t.Errorf("图片尺寸 %s 应输出 %q:\n%s", c.size, c.want, out)
		}
	}
	if out := alCSSFor(&Props{ImageSize: "full"}); strings.Contains(out, "aspect-ratio") {
		t.Errorf("原图尺寸不该固定比例:\n%s", out)
	}
}

func TestArticleListPropsNormalize(t *testing.T) {

	if got := effectiveLimit(nil); got != 6 {
		t.Errorf("nil props 应取缺省 6，实得 %d", got)
	}
	if got := effectiveLimit(&Props{CollectionLimit: 61}); got != 60 {
		t.Errorf("超上限应封顶 60，实得 %d", got)
	}
	if got := effectiveLimit(&Props{CollectionLimit: -1}); got != 6 {
		t.Errorf("负数应回缺省 6，实得 %d", got)
	}

	if got := effectiveColumns(&Props{Display: DisplayList, Columns: "4"}); got != "1" {
		t.Errorf("列表布局列数应恒为 1，实得 %q", got)
	}
	if got := effectiveColumns(&Props{Columns: "4"}); got != "4" {
		t.Errorf("白名单列数 4 应保留，实得 %q", got)
	}
	if got := effectiveColumns(&Props{Columns: "9"}); got != "auto" {
		t.Errorf("非法列数应回落 auto，实得 %q", got)
	}

	if got := gridTemplateColumns(DisplayGrid, "auto"); !strings.Contains(got, "min(100%, 16rem)") {
		t.Errorf("自适应列模板缺少视口封顶: %q", got)
	}
	if got := gridTemplateColumns(DisplayList, "3"); got != "1fr" {
		t.Errorf("列表布局列模板应恒为 1fr，实得 %q", got)
	}

	if got := effectiveTitleTag(&Props{TitleTag: "h5"}); got != "h3" {
		t.Errorf("非法标题标签应回落 h3，实得 %s", got)
	}
	if got := effectiveTitleTag(&Props{TitleTag: "h2"}); got != "h2" {
		t.Errorf("h2 应保留，实得 %s", got)
	}

	if got := effectiveLines(&Props{ExcerptLines: -1}); got != 0 {
		t.Errorf("负行数应回 0，实得 %d", got)
	}
	if got := effectiveLines(&Props{ExcerptLines: 7}); got != 6 {
		t.Errorf("行数应封顶 6，实得 %d", got)
	}

	if got := effectiveLinkPrefix(&Props{}); got != "/" {
		t.Errorf("链接前缀缺省应为 /，实得 %q", got)
	}

	if got := effectiveSkin(&Props{Skin: "half"}); got != SkinDefault {
		t.Errorf("非法设计应回默认，实得 %q", got)
	}
	if got := effectiveSkin(&Props{}); got != SkinDefault {
		t.Errorf("空设计应视作默认，实得 %q", got)
	}
	if got := effectiveSkin(&Props{Skin: "default"}); got != SkinDefault {
		t.Errorf("字面 default 也应视作默认，实得 %q", got)
	}
	if got := effectiveSkin(&Props{Skin: SkinOverlay}); got != SkinOverlay {
		t.Errorf("叠加设计应保留，实得 %q", got)
	}

	if got := effectiveDisplay(&Props{Display: DisplayPaged}); got != DisplayPaged {
		t.Errorf("分页呈现应保留，实得 %q", got)
	}
	if got := effectiveDisplay(&Props{Display: "bogus"}); got != DisplayGrid {
		t.Errorf("非法呈现方式应回网格，实得 %q", got)
	}
	if got := effectiveDisplay(&Props{Display: DisplayCarousel}); got != DisplayCarousel {
		t.Errorf("轮播呈现应保留，实得 %q", got)
	}

	if got := effectivePageSize(&Props{PageSize: 0}); got != defaultPageSize {
		t.Errorf("每页项目数缺省应为 %d，实得 %d", defaultPageSize, got)
	}
	if got := effectivePageSize(&Props{PageSize: 99}); got != maxPageSize {
		t.Errorf("每页项目数应封顶 %d，实得 %d", maxPageSize, got)
	}

	if !effectiveShowMeta(&Props{}) || effectiveShowMeta(&Props{ShowMeta: "off"}) {
		t.Error("元信息缺省显示，off 才隐藏")
	}
	if !effectiveShowImage(&Props{}) || effectiveShowImage(&Props{ShowImage: "off"}) {
		t.Error("封面图缺省显示，off 才隐藏")
	}

	if got := effectiveImageSize(&Props{ImageSize: "huge"}); got != defaultImageSize {
		t.Errorf("非法图片尺寸应回 %s，实得 %q", defaultImageSize, got)
	}
	if got := imageRatio(&Props{ImageSize: "full"}); got != "" {
		t.Errorf("原图尺寸不该固定比例，实得 %q", got)
	}
	if got := imageRatio(&Props{ImageSize: "thumbnail"}); got != "1 / 1" {
		t.Errorf("缩略图比例应为 1 / 1，实得 %q", got)
	}
}

func TestArticleListValidate(t *testing.T) {
	c := &Component{}

	if err := c.Validate(alNodeOf(t, &Props{}), map[string]bool{}); err != nil {
		t.Errorf("空数据源应合法: %v", err)
	}
	if err := c.Validate(alNodeOf(t, &Props{CollectionSource: SourceArticle}), map[string]bool{}); err != nil {
		t.Errorf("content:article 应合法: %v", err)
	}
	if err := c.Validate(alNodeOf(t, &Props{CollectionSource: "content:product"}), map[string]bool{}); err == nil {
		t.Error("不支持的数据源应报错")
	}
	if err := c.Validate(alNodeOf(t, &Props{CollectionLimit: 61}), map[string]bool{}); err == nil {
		t.Error("取几条超上限应报错")
	}
	if err := c.Validate(alNodeOf(t, &Props{Offset: 101}), map[string]bool{}); err == nil {
		t.Error("偏移超上限应报错")
	}
	if err := c.Validate(alNodeOf(t, &Props{PageSize: 49}), map[string]bool{}); err == nil {
		t.Error("每页项目数超上限应报错")
	}

	var many strings.Builder
	for i := 0; i <= maxPickList; i++ {
		fmt.Fprintf(&many, "id-%d,", i)
	}
	if err := c.Validate(alNodeOf(t, &Props{PickedIDs: many.String()}), map[string]bool{}); err == nil {
		t.Error("指定文章超数量上限应报错")
	}
	if err := c.Validate(alNodeOf(t, &Props{Exclude: many.String()}), map[string]bool{}); err == nil {
		t.Error("排除超数量上限应报错")
	}

	ok := &Props{Category: "技术", PickedIDs: "a1,b2", Exclude: "c3", Offset: 3, PageSize: 12,
		Skin: SkinMinimal, ImageSize: "medium", Display: DisplayPaged, ShowMeta: "on"}
	if err := c.Validate(alNodeOf(t, ok), map[string]bool{}); err != nil {
		t.Errorf("合法组合不该报错: %v", err)
	}
}

type fakeArticles struct{}

func (fakeArticles) ResolveCollection(_ context.Context, source string, _ map[string]string) ([]map[string]any, error) {
	if source != SourceArticle {
		return nil, fmt.Errorf("未知集合源 %q", source)
	}
	return []map[string]any{
		{"id": 1, "slug": "first", "title": "第一篇", "excerpt": "摘要一", "featuredImage": "https://x/1.jpg"},
		{"id": 2, "slug": "second", "title": "第二篇", "excerpt": "摘要二"},
		{"id": 3, "slug": "third", "title": "第三篇"},
	}, nil
}

// fakePager 同时是 CollectionResolver 与 CollectionPager，用来守「过滤器/偏移/条数真的下推」。
type fakePager struct {
	items   []map[string]any
	queries []core.CollectionQuery
	filters []map[string]string
}

func (f *fakePager) ResolveCollection(_ context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	if source != SourceArticle {
		return nil, fmt.Errorf("未知集合源 %q", source)
	}
	f.filters = append(f.filters, filter)
	return f.items, nil
}

func (f *fakePager) ResolveCollectionPage(_ context.Context, source string, q core.CollectionQuery) (core.CollectionPage, error) {
	if source != SourceArticle {
		return core.CollectionPage{}, fmt.Errorf("未知集合源 %q", source)
	}
	f.queries = append(f.queries, q)
	f.filters = append(f.filters, q.Filter)
	start := q.Offset
	if start > len(f.items) {
		start = len(f.items)
	}
	end := len(f.items)
	if q.Limit > 0 && start+q.Limit < end {
		end = start + q.Limit
	}
	return core.CollectionPage{Items: append([]map[string]any(nil), f.items[start:end]...), Total: len(f.items)}, nil
}

func pagedArticles() []map[string]any {
	return []map[string]any{
		{"id": "a1", "slug": "first", "title": "第一篇", "excerpt": "摘要一", "featuredImage": "https://x/1.jpg", "category": "技术"},
		{"id": "b2", "slug": "second", "title": "第二篇", "category": []any{"生活"}},
		{"id": "c3", "slug": "third", "title": "第三篇"},
	}
}

func TestArticleListBuildView(t *testing.T) {

	v, err := BuildView(alNodeOf(t, &Props{}), &Props{}, nil)
	if err != nil {
		t.Fatalf("空源不该报错: %v", err)
	}
	if !v.Empty || v.EmptyText != "" {
		t.Errorf("空源应由模板兜底空态文案，Go 视图不持有默认文案，实得 Empty=%v text=%q", v.Empty, v.EmptyText)
	}
	if html := alRenderTemplate(t, v); !strings.Contains(html, "暂无文章") {
		t.Errorf("空态模板应渲染兜底文案 暂无文章：%s", html)
	}

	ctx := &core.RenderContext{Collection: fakeArticles{}}
	v, err = BuildView(alNodeOf(t, &Props{CollectionSource: SourceArticle}),
		&Props{CollectionSource: SourceArticle}, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if v.Empty || len(v.Cards) != 3 {
		t.Fatalf("应有 3 张卡片，实得 Empty=%v cards=%d", v.Empty, len(v.Cards))
	}
	c0 := v.Cards[0]
	if c0.Title != "第一篇" || c0.Href != "/first" || !c0.HasImage || !c0.HasExcerpt || !c0.ShowImage {
		t.Errorf("卡片字段映射错: %+v", c0)
	}

	if v.Cards[1].HasImage || !v.Cards[1].HasExcerpt {
		t.Errorf("第二篇应无图有摘要: %+v", v.Cards[1])
	}
	if v.Cards[2].HasExcerpt {
		t.Errorf("第三篇应无摘要: %+v", v.Cards[2])
	}

	v, err = BuildView(alNodeOf(t, &Props{CollectionSource: SourceArticle, CollectionLimit: 2}),
		&Props{CollectionSource: SourceArticle, CollectionLimit: 2}, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if len(v.Cards) != 2 || v.Cards[0].Title != "第一篇" {
		t.Errorf("截断应保留源序前 2 条: %+v", v.Cards)
	}

	v, err = BuildView(alNodeOf(t, &Props{CollectionSource: SourceArticle, OrderBy: "oldest"}),
		&Props{CollectionSource: SourceArticle, OrderBy: "oldest"}, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if v.Cards[0].Title != "第三篇" {
		t.Errorf("oldest 应反转源序，首条实得 %q", v.Cards[0].Title)
	}
}

// TestArticleListPickedOrder 守「指定文章」：给定顺序即展示顺序，缺失跳过，超 limit 截断，且不看偏移。
func TestArticleListPickedOrder(t *testing.T) {
	v := alBuild(t, &Props{CollectionSource: SourceArticle, PickedIDs: "c3, a1, missing"}, &fakePager{items: pagedArticles()})
	if got := strings.Join(alTitles(v), ","); got != "第三篇,第一篇" {
		t.Errorf("勾选顺序应原样输出并跳过缺失项，实得 %q", got)
	}

	v = alBuild(t, &Props{CollectionSource: SourceArticle, PickedIDs: "c3,a1", CollectionLimit: 1}, &fakePager{items: pagedArticles()})
	if got := strings.Join(alTitles(v), ","); got != "第三篇" {
		t.Errorf("勾选结果应被取几条截断，实得 %q", got)
	}

	v = alBuild(t, &Props{CollectionSource: SourceArticle, PickedIDs: "c3,a1", Offset: 1}, &fakePager{items: pagedArticles()})
	if got := strings.Join(alTitles(v), ","); got != "第三篇,第一篇" {
		t.Errorf("勾选不受偏移影响，实得 %q", got)
	}

	v = alBuild(t, &Props{CollectionSource: SourceArticle, PickedIDs: "a1,c3", OrderBy: OrderOldest}, &fakePager{items: pagedArticles()})
	if got := strings.Join(alTitles(v), ","); got != "第一篇,第三篇" {
		t.Errorf("勾选优先于排序，实得 %q", got)
	}
}

// TestArticleListExclude 守「排除」：id 与 slug 都算命中，且不影响其余条目的相对顺序。
func TestArticleListExclude(t *testing.T) {
	v := alBuild(t, &Props{CollectionSource: SourceArticle, Exclude: "b2, first"}, &fakePager{items: pagedArticles()})
	if got := strings.Join(alTitles(v), ","); got != "第三篇" {
		t.Errorf("排除应同时按 id 与 slug 命中，实得 %q", got)
	}

	v = alBuild(t, &Props{CollectionSource: SourceArticle, Exclude: "missing"}, &fakePager{items: pagedArticles()})
	if len(v.Cards) != 3 {
		t.Errorf("排除不存在的键不该丢卡片，实得 %d 张", len(v.Cards))
	}
}

// TestArticleListCustomOrderFallback：排序选「自定义顺序」但没勾文章时退化成默认顺序，不报错。
func TestArticleListCustomOrderFallback(t *testing.T) {
	v := alBuild(t, &Props{CollectionSource: SourceArticle, OrderBy: OrderCustom}, &fakePager{items: pagedArticles()})
	if got := strings.Join(alTitles(v), ","); got != "第一篇,第二篇,第三篇" {
		t.Errorf("自定义顺序无手选时应保持源序，实得 %q", got)
	}
}

// TestArticleListCategoryFilter 守分类过滤真的下推给集合源（filter key = category）。
func TestArticleListCategoryFilter(t *testing.T) {
	pager := &fakePager{items: pagedArticles()}
	alBuild(t, &Props{CollectionSource: SourceArticle, Category: " 技术 "}, pager)
	if len(pager.filters) == 0 {
		t.Fatal("应发出至少一次集合查询")
	}
	if got := pager.filters[0]["category"]; got != "技术" {
		t.Errorf("分类应作为 category 过滤器下发，实得 %q（filter=%v）", got, pager.filters[0])
	}

	plain := &fakePager{items: pagedArticles()}
	alBuild(t, &Props{CollectionSource: SourceArticle}, plain)
	if plain.filters[0] != nil {
		t.Errorf("未选分类不该带过滤器，实得 %v", plain.filters[0])
	}
}

// TestArticleListOffsetWindow 守偏移与条数在支持分页的集合源上下推。
func TestArticleListOffsetWindow(t *testing.T) {
	pager := &fakePager{items: pagedArticles()}
	v := alBuild(t, &Props{CollectionSource: SourceArticle, Offset: 1, CollectionLimit: 1}, pager)
	if got := strings.Join(alTitles(v), ","); got != "第二篇" {
		t.Errorf("偏移 1 取 1 条应为第二篇，实得 %q", got)
	}
	if len(pager.queries) != 1 || pager.queries[0].Offset != 1 || pager.queries[0].Limit != 1 {
		t.Errorf("偏移/条数应下推给集合源，实得 %+v", pager.queries)
	}
}

// TestArticleListPaginationView 守页码分页：数据仍全量出卡片，只有分出一页以上才输出页码条。
func TestArticleListPaginationView(t *testing.T) {
	v := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayPaged, PageSize: 2}, &fakePager{items: pagedArticles()})
	if len(v.Cards) != 3 {
		t.Fatalf("分页不该减少渲染的卡片数，实得 %d", len(v.Cards))
	}
	if !v.Paged || v.PageSize != 2 || len(v.Pages) != 2 {
		t.Fatalf("应分 2 页且每页 2 条，实得 Paged=%v size=%d pages=%d", v.Paged, v.PageSize, len(v.Pages))
	}
	if !v.Pages[0].Active || v.Pages[1].Active {
		t.Errorf("只应第一页处于当前态: %+v", v.Pages)
	}
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-sky-al-pager" {
		t.Errorf("分页视图应声明触发特征，实得 %v", attrs)
	}

	single := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayPaged, PageSize: 3}, &fakePager{items: pagedArticles()})
	if single.Paged || len(single.Pages) != 0 {
		t.Errorf("只有一页时不该输出页码条: %+v", single)
	}
	if attrs, _ := single.DeclareFeatures(); attrs != nil {
		t.Errorf("未分页时不该声明特征，实得 %v", attrs)
	}

	off := alBuild(t, &Props{CollectionSource: SourceArticle, PageSize: 1}, &fakePager{items: pagedArticles()})
	if off.Paged {
		t.Errorf("分页禁用时不该输出页码条: %+v", off)
	}
}

// TestArticleListEnhanceBlockRegistered 守分页增强脚本真的进了构建的增强块清单。
func TestArticleListEnhanceBlockRegistered(t *testing.T) {
	found := false
	for _, b := range core.OwnedEnhanceBlocks() {
		hit := false
		for _, feat := range b.Feats {
			if feat == "data-sky-al-pager" {
				hit = true
			}
		}
		if !hit {
			continue
		}
		found = true
		if len(b.Fns) != 1 || b.Fns[0] != "initArticleListPager" {
			t.Errorf("增强块应登记 initArticleListPager，实得 %v", b.Fns)
		}
		for _, want := range []string{"function initArticleListPager", "skyAlPageSize", "data-sky-al-pager-nav"} {
			if !strings.Contains(b.Source, want) {
				t.Errorf("增强源码缺少 %q", want)
			}
		}
	}
	if !found {
		t.Error("没有登记 data-sky-al-pager 的增强块")
	}
}

type alRenderCtx struct {
	Classes string
	NodeID  string
	V       View
}

func alRenderTemplate(t *testing.T, v View) string {
	t.Helper()
	return alRenderTemplateWithT(t, v, func(_, fallback string) string { return fallback })
}

func alRenderTemplateWithT(t *testing.T, v View, translate func(key, fallback string) string) string {
	t.Helper()
	src, ok := core.OwnedTemplate("article_list")
	if !ok {
		t.Fatal("article_list 模板未注册")
	}
	card, ok := core.OwnedTemplate("article_list_card")
	if !ok {
		t.Fatal("article_list_card 模板未注册")
	}
	loader, err := jetpkg.NewComponentLoader(fstest.MapFS{
		"article_list.html":      {Data: []byte(src)},
		"article_list_card.html": {Data: []byte(card)},
	})
	if err != nil {
		t.Fatalf("装配组件加载器失败: %v", err)
	}
	tpl, err := jetpkg.NewJetSetFromLoader(loader).GetTemplate("article_list.html")
	if err != nil {
		t.Fatalf("解析模板失败: %v", err)
	}
	var buf strings.Builder
	vars := jet.VarMap{}
	vars.Set("t", translate)
	if err := tpl.Execute(&buf, vars, alRenderCtx{Classes: "sky-c-al1", NodeID: "al1", V: v}); err != nil {
		t.Fatalf("渲染模板失败: %v", err)
	}
	return buf.String()
}

// TestArticleListTemplatePager 守静态产物里的页码条形态：脚本靠这些 data-* 与隐藏标记接管。
func TestArticleListTemplatePager(t *testing.T) {
	v := alBuild(t, &Props{CollectionSource: SourceArticle, Display: DisplayPaged, PageSize: 2}, &fakePager{items: pagedArticles()})
	html := alRenderTemplate(t, v)
	for _, want := range []string{
		`data-sky-al-pager="numbers"`,
		`data-sky-al-page-size="2"`,
		`class="sky-article-list-pager pagination-pages" aria-label="分页" data-sky-al-pager-nav`,
		`class="pagination-btn is-active" data-sky-al-page="1" aria-current="page"`,
		`class="pagination-btn" data-sky-al-page="2"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("分页产物缺少 %q\n%s", want, html)
		}
	}
	if strings.Count(html, `class="sky-article-list-card`) != 3 {
		t.Errorf("分页后卡片仍应全量渲染: %s", html)
	}

	plain := alRenderTemplate(t, alBuild(t, &Props{CollectionSource: SourceArticle}, &fakePager{items: pagedArticles()}))
	if strings.Contains(plain, "data-sky-al-pager") {
		t.Errorf("未开分页不该输出分页标记: %s", plain)
	}
}

// TestArticleListTemplateSkinMedia 守极简皮肤与「封面图 off」都不输出图片块，且卡片打上 is-plain。
func TestArticleListTemplateSkinMedia(t *testing.T) {
	defaultHTML := alRenderTemplate(t, alBuild(t, &Props{CollectionSource: SourceArticle}, &fakePager{items: pagedArticles()}))
	if !strings.Contains(defaultHTML, "sky-article-list-media") {
		t.Errorf("默认皮肤应输出封面: %s", defaultHTML)
	}

	minimal := alRenderTemplate(t, alBuild(t, &Props{CollectionSource: SourceArticle, Skin: SkinMinimal}, &fakePager{items: pagedArticles()}))
	if strings.Contains(minimal, "sky-article-list-media") {
		t.Errorf("极简皮肤不该输出封面: %s", minimal)
	}
	if !strings.Contains(minimal, "sky-article-list-card is-plain") {
		t.Errorf("极简皮肤卡片应带 is-plain: %s", minimal)
	}

	noImage := alRenderTemplate(t, alBuild(t, &Props{CollectionSource: SourceArticle, ShowImage: "off"}, &fakePager{items: pagedArticles()}))
	if strings.Contains(noImage, "sky-article-list-media") {
		t.Errorf("封面图 off 时不该输出图片: %s", noImage)
	}
}

// TestArticleListHrefSingleSlash 守链接拼接：slug 自带前导斜杠时不能拼出协议相对地址 //xxx。
func TestArticleListHrefSingleSlash(t *testing.T) {
	items := []map[string]any{
		{"id": "a1", "slug": "/dddd", "title": "带斜杠"},
		{"id": "b2", "slug": "plain", "title": "不带斜杠"},
	}
	cases := []struct {
		prefix string
		want   []string
	}{
		{"", []string{"/dddd", "/plain"}},
		{"/blog", []string{"/blog/dddd", "/blog/plain"}},
		{"/blog/", []string{"/blog/dddd", "/blog/plain"}},
	}
	for _, c := range cases {
		p := &Props{CollectionSource: SourceArticle, LinkPrefix: c.prefix}
		v := alBuild(t, p, &fakePager{items: items})
		if len(v.Cards) != 2 {
			t.Fatalf("prefix %q：应有两张卡片", c.prefix)
		}
		for i, want := range c.want {
			got := v.Cards[i].Href
			if got != want {
				t.Errorf("prefix %q 第 %d 条 href = %q，期望 %q", c.prefix, i, got, want)
			}
			if strings.Contains(got, "//") {
				t.Errorf("prefix %q 第 %d 条 href 出现协议相对地址: %q", c.prefix, i, got)
			}
		}
	}
}

// TestArticleListTemplateMeta 守元信息行：分类/日期/作者有空才渲染，off 时整行不出现。
func TestArticleListTemplateMeta(t *testing.T) {
	html := alRenderTemplate(t, alBuild(t, &Props{CollectionSource: SourceArticle}, &fakePager{items: pagedArticles()}))
	if !strings.Contains(html, `class="sky-article-list-meta"`) {
		t.Errorf("有分类时应输出元信息行: %s", html)
	}
	if !strings.Contains(html, ">技术</span>") || !strings.Contains(html, ">生活</span>") {
		t.Errorf("分类应进入元信息行（含数组字段）: %s", html)
	}
	if strings.Count(html, `class="sky-article-list-meta"`) != 2 {
		t.Errorf("只有带元信息的卡片才输出元信息行: %s", html)
	}

	off := alRenderTemplate(t, alBuild(t, &Props{CollectionSource: SourceArticle, ShowMeta: "off"}, &fakePager{items: pagedArticles()}))
	if strings.Contains(off, "sky-article-list-meta") {
		t.Errorf("元信息 off 时不该输出: %s", off)
	}
}

func BenchmarkArticleDefaultCSS(b *testing.B) {
	p := &Props{}
	b.ReportAllocs()
	defer b.ReportMetric(float64(len(alCSSFor(p))), "css-bytes")
	for b.Loop() {
		_ = alCSSFor(p)
	}
}

func BenchmarkArticleDefaultCards(b *testing.B) {
	p := &Props{DataMode: DataModeStatic, StaticItems: make([]StaticArticle, 12)}
	for i := range p.StaticItems {
		p.StaticItems[i].Title = "夏日旅行手记"
		p.StaticItems[i].Slug = "summer"
	}
	n := core.Node{ID: "posts", Type: Type}
	ctx := core.RenderContext{}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildView(&n, p, &ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func TestArticleCardsWithoutDestination(t *testing.T) {
	title := strings.Repeat("LongTitle", 8)
	v := alBuild(t, &Props{DataMode: DataModeStatic, StaticItems: []StaticArticle{
		{Title: title, Excerpt: "完整摘要", FeaturedImage: "/cover.jpg"},
		{Title: "无封面的文章"},
	}}, nil)
	html := alRenderTemplate(t, v)
	for _, want := range []string{title, "完整摘要", "无封面的文章", "sky-article-list-card is-plain", "loading=\"lazy\""} {
		if !strings.Contains(html, want) {
			t.Errorf("静态卡片缺少 %s: %s", want, html)
		}
	}
	if strings.Contains(html, "href=") || strings.Count(html, "<img") != 1 {
		t.Errorf("未设置 slug 不应产生链接，无图文章不应输出图片: %s", html)
	}
}

func TestArticleCardStylesOnlyForEnabledFeatures(t *testing.T) {
	base := alCSSFor(&Props{})
	if strings.Contains(base, ".sky-article-list-pager") || !strings.Contains(base, "overflow-wrap: anywhere") {
		t.Error("普通列表应换行显示长标题和摘要，并省略分页样式")
	}
	paged := alCSSFor(&Props{Display: DisplayPaged, ColumnsMobile: "2", CardGap: "9px"})
	for _, want := range []string{".sky-article-list-pager {", "justify-content: center", "repeat(2, minmax(0, 1fr))", "gap: 9px;"} {
		if !strings.Contains(paged, want) {
			t.Errorf("分页列表缺少样式 %s", want)
		}
	}
}
