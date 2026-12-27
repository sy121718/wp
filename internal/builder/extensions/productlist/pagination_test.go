package productlist

import (
	"context"
	json "go_wp/pkg/jsonx"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

type fakePager struct {
	fakeCollection
	GotOffset int
	GotLimit  int
	GotOrder  string
	Total     int
	Called    bool
}

func (f *fakePager) ResolveCollectionPage(_ context.Context, _ string, q core.CollectionQuery) (core.CollectionPage, error) {
	f.Called = true
	f.GotOffset, f.GotLimit, f.GotOrder = q.Offset, q.Limit, q.OrderBy
	items := make([]map[string]any, 0, q.Limit)
	for i := 0; i < q.Limit && q.Offset+i < f.Total; i++ {
		items = append(items, map[string]any{
			"id":    "p" + strconv.Itoa(q.Offset+i),
			"title": "第 " + strconv.Itoa(q.Offset+i) + " 条",
		})
	}
	return core.CollectionPage{Items: items, Total: f.Total}, nil
}

func TestProductListPagerFollowsAuthorSetting(t *testing.T) {
	items := []map[string]any{{"name": "一"}, {"name": "二"}, {"name": "三"}, {"name": "四"}, {"name": "五"}}
	for _, tc := range []struct {
		name                  string
		pageSize, page, total int
		wantHost, wantNext    bool
	}{
		{"禁用分页即使留有页码也只取前四件", 0, 2, 5, false, false},
		{"每页四件可接着翻页", 4, 1, 5, true, true},
		{"仅一页仍保留分页宿主", 4, 1, 4, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := buildViewOf(t, itemsColl(items[:tc.total]...), map[string]any{
				"collectionLimit": 4, "pageSize": tc.pageSize, "page": tc.page,
				"titleField": "item.name", "toolbar": "pageSize",
			}, "")
			dataURL, err := url.Parse(v.DataURL)
			if err != nil || dataURL.Query().Get("page") != "1" || dataURL.Query().Get("pageSize") != "4" {
				t.Fatalf("首屏取数应为第 1 页四件，实际 %s", v.DataURL)
			}
			_, classes := v.DeclareFeatures()
			if slices.Contains(classes, "pagination-pages") != tc.wantHost {
				t.Fatalf("分页公共样式登记与宿主不一致：%v", classes)
			}
			html := renderProductList(t, v)
			if strings.Contains(html, "data-catalog-prev") != tc.wantHost || strings.Contains(html, "data-catalog-next") != tc.wantHost {
				t.Fatal("未按分页开关提供翻页文案")
			}
			_, results, _ := strings.Cut(html, `<div data-catalog-results>`)
			if n := strings.Count(results, `<li class="sky-product-list-item">`); n != 4 || !strings.Contains(results, `>四</h3>`) || strings.Contains(results, `>五</h3>`) {
				t.Fatalf("首屏未保留前四件商品：%s", results)
			}
			_, nav, hasNav := strings.Cut(results, `<nav `)
			tag, _, _ := strings.Cut(nav, `>`)
			if hasNav != tc.wantHost || hasNav && (!strings.Contains(tag, "data-catalog-pager") || strings.Contains(tag, " hidden") == tc.wantNext || strings.Contains(nav, `<nav `)) {
				t.Fatalf("分页宿主应只在启用分页时存在，且仅一页时隐藏：%s", results)
			}
			if strings.Contains(nav, `rel="next"`) != tc.wantNext || strings.Contains(html, `>20 条</a>`) != tc.wantHost {
				t.Fatalf("下一页或条数选项与作者设置不一致：%s", html)
			}
		})
	}
}

func TestBuildViewPushesPaginationToSQL(t *testing.T) {
	pager := &fakePager{Total: 50}
	var p Props
	if err := json.Unmarshal(propsOf(t, withFields(map[string]any{"page": 2, "pageSize": 4})), &p); err != nil {
		t.Fatalf("props 解码失败: %v", err)
	}
	view, err := BuildView(nodeOf(t, nil), &p, &core.RenderContext{Collection: pager})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if !pager.Called {
		t.Fatal("第 2 页应当走按页取数（ResolveCollectionPage），实际仍走「整批取回再切内存」")
	}
	if pager.GotOffset != 4 || pager.GotLimit != 4 {
		t.Fatalf("分页参数应下推 offset=4 limit=4，实际 offset=%d limit=%d", pager.GotOffset, pager.GotLimit)
	}
	if len(view.Cards) != 4 {
		t.Fatalf("本页应有 4 张卡，实际 %d", len(view.Cards))
	}
	if !view.HasNext {
		t.Fatal("总量 50 且停在第 2 页，应判定还有下一页")
	}
}

func TestBuildViewPagedFirstAndLastPageShareOrder(t *testing.T) {
	for _, page := range []int{1, 2, 11} {
		pager := &fakePager{Total: 161}
		view := buildViewOf(t, pager, map[string]any{
			"layout": LayoutPagedGrid, "collectionLimit": 8, "pageSize": 16, "page": page,
			"titleField": "item.title", "orderBy": OrderPriceDesc,
		}, "")
		if !pager.Called || pager.GotOffset != (page-1)*16 || pager.GotLimit != 16 || pager.GotOrder != OrderPriceDesc || pager.Source != "" {
			t.Fatalf("第 %d 页未按完整条件下推排序和分页：%+v", page, pager)
		}
		if view.TotalPages != 11 || view.HasPrev != (page > 1) || view.HasNext != (page < 11) || len(view.Cards) != min(16, 161-pager.GotOffset) || view.Cards[0].ID != "p"+strconv.Itoa(pager.GotOffset) {
			t.Fatalf("第 %d 页结果错误，页数 %d 商品数 %d", page, view.TotalPages, len(view.Cards))
		}
		uri, err := url.Parse(view.DataURL)
		if err != nil || uri.Query().Get("sort") != pager.GotOrder || uri.Query().Get("page") != strconv.Itoa(page) || uri.Query().Get("pageSize") != "16" {
			t.Fatalf("动态查询与首屏口径不符 %s", view.DataURL)
		}
	}
}

func TestBuildViewRelatedFallbackKeepsPagedOrder(t *testing.T) {
	src := &pickedSource{}
	ctx := ctxWithOptions(src)
	ctx.Content = ctxStubContent{"product.id": pickA, "product.categoryIds": pickB}
	p := &Props{CollectionSource: collectionSourceProduct, RelatedTo: "current", TitleField: "item.name", Page: 2, PageSize: 16, OrderBy: OrderNewest}
	_, err := BuildView(nodeOf(t, nil), p, ctx)
	if err != nil || len(src.queries) != 2 || src.queries[0].Filter[filterKeyRelatedTo] != pickA || src.queries[1].Filter[filterKeyCategoryIDs] != pickB {
		t.Fatalf("关联商品未回退至同类 %v %v", src.queries, err)
	}
	for _, q := range src.queries {
		if q.OrderBy != OrderNewest || q.Offset != 16 || q.Limit != 16 {
			t.Fatalf("同类回退未沿用排序分页参数 %+v", q)
		}
	}
}

func TestBuildViewSortsBeforeWindowWithoutPager(t *testing.T) {
	src := &fakeCollection{items: []map[string]any{
		{"id": "a", "minPrice": 4}, {"id": "b", "minPrice": 2}, {"id": "c", "minPrice": 3}, {"id": "d", "minPrice": 1},
	}}
	for i, want := range []string{"db", "ca"} {
		view := buildViewOf(t, src, map[string]any{"orderBy": OrderPriceAsc, "pageSize": 2, "page": i + 1, "collectionLimit": 1}, "")
		if len(view.Cards) != 2 || view.Cards[0].ID+view.Cards[1].ID != want || view.TotalPages != 2 || src.items[0]["id"] != "a" {
			t.Fatalf("整批解析器未按完整数据排序切片，期望 %s，实际 %+v", want, view.Cards)
		}
	}
}

func TestBuildViewDegradesWithoutPager(t *testing.T) {
	coll := &fakeCollection{items: []map[string]any{{"id": "a", "title": "A"}}}
	var p Props
	if err := json.Unmarshal(propsOf(t, withFields(map[string]any{"page": 2, "pageSize": 4})), &p); err != nil {
		t.Fatalf("props 解码失败: %v", err)
	}
	if _, err := BuildView(nodeOf(t, nil), &p, &core.RenderContext{Collection: coll}); err != nil {
		t.Fatalf("没有分页能力时不应报错，实际: %v", err)
	}
}

func TestProductPagerRendersOneCurrentButton(t *testing.T) {
	for _, tc := range []struct{ page, total, numbers, gaps int }{
		{1, 2, 1, 0},
		{2, 3, 2, 0},
		{10, 20, 6, 2},
	} {
		v := buildViewOf(t, &fakePager{Total: tc.total}, map[string]any{"layout": LayoutPagedGrid, "pageSize": 1, "page": tc.page}, "")
		markup := renderProductList(t, v)
		_, content, ok := strings.Cut(markup, "<nav data-catalog-pager")
		nav, _, _ := strings.Cut(content, "</nav>")
		if !ok || !strings.Contains(nav, `class="pagination-pages"`) || strings.Contains(nav, "<ul") || strings.Contains(nav, "<li") || strings.Count(nav, `aria-current="page"`) != 1 ||
			!strings.Contains(nav, `">`+strconv.Itoa(tc.page)+`</span>`) ||
			strings.Count(nav, `class="pagination-btn is-active" aria-current="page" tabindex="-1"`) != 1 ||
			strings.Count(nav, `<a class="pagination-btn"`)-strings.Count(nav, ` rel="`) != tc.numbers ||
			strings.Contains(nav, `data-catalog-page="`+strconv.Itoa(tc.page)+`"`) ||
			strings.Count(nav, `class="pagination-btn is-disabled" aria-hidden="true"`) != tc.gaps {
			t.Fatalf("第 %d 页出现重复当前页、列表符号或页码窗口错误：%s", tc.page, nav)
		}
		if tc.page > 1 && strings.Index(nav, `rel="prev"`) > strings.Index(nav, `aria-current="page"`) || tc.page < tc.total && strings.Index(nav, `rel="next"`) < strings.Index(nav, `aria-current="page"`) {
			t.Fatalf("前后页按钮没有环绕页码：%s", nav)
		}
	}
	var css core.CSSBuckets
	compileCSS("pager", &Props{CollectionSource: collectionSourceProduct, PageSize: 4}, &css)
	out := css.LayeredCSS()
	if strings.Contains(out, ".pagination-btn") || strings.Contains(out, ".sky-product-list-page") {
		t.Error("商品组件不应再定义独立分页按钮样式")
	}
	for _, token := range []string{"[data-catalog-pager]", "font-variant-numeric: tabular-nums"} {
		if !strings.Contains(out, token) {
			t.Errorf("分页样式缺少 %s", token)
		}
	}
}

func TestUnusedPagerOmitsLocalCSS(t *testing.T) {
	for _, tc := range []Props{
		{CollectionSource: collectionSourceProduct},
		{CollectionSource: collectionSourceProduct, PickedIDs: pickA, PageSize: 4},
		{StaticItems: []StaticItem{{Title: "甲"}}, PageSize: 4},
		{Layout: LayoutCarousel, StaticItems: []StaticItem{{Title: "甲"}, {Title: "乙"}}, PageSize: 1},
	} {
		var css core.CSSBuckets
		compileCSS("pager", &tc, &css)
		if strings.Contains(css.LayeredCSS(), "[data-catalog-pager]") {
			t.Errorf("没有分页宿主时不应输出分页规则: %+v", tc)
		}
	}
}
