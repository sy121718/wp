package productlist

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
)

const (
	pickA       = "a1111111-1111-4111-8111-111111111111"
	pickB       = "b2222222-2222-4222-8222-222222222222"
	pickMissing = "c3333333-3333-4333-8333-333333333333"
)

func TestPickedProductControl(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(controls, func(c core.Control) bool { return c.Key == "pickedIds" })
	if i < 0 {
		t.Fatal("缺少指定商品")
	}
	if c := controls[i]; c.Kind != core.ControlProductPicker || c.Section != "collection" || c.Label != "指定商品" || len(c.Options) != 0 {
		t.Fatalf("指定商品声明错误 %+v", c)
	}
	var ids []string
	for i := 1; i <= 50; i++ {
		ids = append(ids, fmt.Sprintf("00000000-0000-4000-8000-%012d", i))
	}
	fifty := strings.Join(ids, ",")
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{"", true}, {fifty + "," + ids[0], true}, {fifty + "," + pickA, false}, {",", false}, {pickA + ",oops", false},
	} {
		node := nodeOf(t, map[string]any{"collectionSource": collectionSourceProduct, "titleField": "item.name", "pickedIds": tc.raw})
		if err := Widget.Validate(node, map[string]bool{}); (err == nil) != tc.valid {
			t.Fatalf("选择校验不符，期望通过 %v，实际 %v", tc.valid, err)
		}
	}
}

type pickedSource struct {
	fakeCollection
	queries []core.CollectionQuery
}

func (s *pickedSource) ResolveCollectionPage(_ context.Context, source string, q core.CollectionQuery) (core.CollectionPage, error) {
	s.Source = source
	s.queries = append(s.queries, q)
	return core.CollectionPage{Items: s.items, Total: 123}, nil
}

func TestPickedProductCompile(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	node := nodeOf(t, map[string]any{
		"dataMode": "collection", "collectionSource": collectionSourceProduct,
		"pickedIds":  strings.ToUpper(pickB) + ", " + pickMissing + "," + pickA + "," + pickB,
		"titleField": "item.name", "filterStatus": "draft", "filterFromArchive": "on", "relatedTo": "current",
		"filterCategoryId": pickMissing, "orderBy": "priceAsc", "collectionLimit": 1, "page": 2, "pageSize": 1,
		"toolbar": "sort,onSale", "filters": "categories", "quickView": true,
	})
	page := &builder.Page{Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}}, Root: []*core.Node{node}}
	if sources := core.CollectionSourcesOf(page.Root); !slices.Equal(sources, []string{collectionSourceProduct}) {
		t.Fatalf("商品发布依赖丢失 %v", sources)
	}
	cache := builder.NewMemoryNodeCache(10)
	src := &pickedSource{}
	// 同一份文档与缓存重复发布，已失效的商品不能来自上次构建。
	for _, kind := range []string{"画布", "预览", "发布", "再次发布"} {
		src.items = []map[string]any{
			{"id": pickA, "name": "商品甲", "price": 1},
			{"id": "other", "name": "未选商品"},
			{"id": pickB, "name": "商品乙", "price": 9},
		}
		if kind == "再次发布" {
			src.items = src.items[1:2]
		}
		opts := []builder.CompileOption{builder.WithComponentSet(set), builder.WithCollectionResolver(src), builder.WithNodeCache(cache)}
		switch kind {
		case "画布":
			opts = append(opts, builder.WithCompileMode(builder.CompileModePreview), builder.WithCanvasSlotFrames())
		case "预览":
			opts = append(opts, builder.WithCompileMode(builder.CompileModePreview), builder.WithInteractivePreview())
		default:
			opts = append(opts, builder.WithCompileMode(builder.CompileModePublish))
		}
		src.queries = nil
		result, err := builder.Compile(page, opts...)
		if err != nil {
			t.Fatalf("%s 编译失败 %v", kind, err)
		}
		if src.Source != collectionSourceProduct || len(src.queries) != 1 || src.Filter != nil {
			t.Fatalf("%s 未按一次指定集合查询 %v", kind, src.queries)
		}
		q := src.queries[0]
		if q.Offset != 0 || q.Limit != 3 || q.OrderBy != "" || !maps.Equal(q.Filter, map[string]string{"ids": pickB + "," + pickMissing + "," + pickA, "status": "published"}) {
			t.Fatalf("%s 指定查询被其它条件覆盖 %+v", kind, q)
		}
		html := result.HTML
		for _, token := range []string{"未选商品", "data-site-read=", "data-site-catalog", "data-catalog-default-query=", "data-catalog-card>"} {
			if strings.Contains(html, token) {
				t.Fatalf("%s 手选结果混入 %q", kind, token)
			}
		}
		a, b := strings.Index(html, "商品甲"), strings.Index(html, "商品乙")
		if kind == "再次发布" {
			if a >= 0 || b >= 0 || !strings.Contains(html, "暂无商品") {
				t.Fatalf("商品失效后没有清空列表")
			}
		} else if b < 0 || a <= b || strings.Count(html, "data-quick-id=") != 2 {
			t.Fatalf("%s 未按指定顺序展示两件商品，位置 %d %d", kind, b, a)
		}
	}
}

func TestPickedProductsClearAndStatic(t *testing.T) {
	src := &fakeCollection{items: []map[string]any{{"id": pickA, "name": "商品甲"}}}
	v := buildViewOf(t, src, map[string]any{"titleField": "item.name", "pickedIds": " ", "filterBrandId": pickB}, "")
	if src.Filter["brandId"] != pickB || len(v.Cards) != 1 || v.DataURL == "" {
		t.Fatal("清除指定商品后应恢复普通筛选")
	}
	v = buildViewOf(t, nil, map[string]any{"dataMode": "static", "titleField": "item.name", "pickedIds": pickB, "staticItems": []any{map[string]string{"title": "手填"}}}, "")
	if len(v.Cards) != 1 || v.Cards[0].Title != "手填" {
		t.Fatal("手填卡片不应被选择器覆盖")
	}
}

func TestPickedProductsNeverFallBackToCurrentPage(t *testing.T) {
	ctx := archiveCtx("category", pickB)
	ctx.Content = ctxStubContent{"product.id": pickA, "product.categoryIds": pickB}
	ctx.CanvasSlotFrames = true
	src := &ctxProductCol{fn: func(filter map[string]string) []map[string]any {
		if filter["ids"] == pickMissing {
			return nil
		}
		return []map[string]any{{"id": pickA, "name": "当前商品"}}
	}}
	ctx.Collection = src
	p := &Props{CollectionSource: collectionSourceProduct, TitleField: "item.name", FilterFromArchive: "on", RelatedTo: "current", PickedIDs: pickA}
	node := &core.Node{ID: "list1", Type: Type}
	v, err := BuildView(node, p, ctx)
	if err != nil || len(v.Cards) != 1 || v.Cards[0].ID != pickA || len(src.calls) != 1 || len(src.calls[0]) != 2 {
		t.Fatalf("明确指定当前商品后不应被推荐或归档上下文覆盖，调用 %v，错误 %v", src.calls, err)
	}
	p.PickedIDs = pickMissing
	node.Children = []*core.Node{{ID: "template", Type: "core.container"}}
	v, err = BuildView(node, p, ctx)
	if err != nil || !v.Empty || v.Sample || len(v.Cards) != 0 || len(src.calls) != 2 || src.calls[1]["ids"] != pickMissing {
		t.Fatalf("指定商品失效后不应出现示例或推荐商品，调用 %v，错误 %v", src.calls, err)
	}
	p.PickedIDs = "bad-id"
	if _, err := BuildView(node, p, ctx); err == nil || len(src.calls) != 2 {
		t.Fatalf("非法选择不能退回普通筛选，调用 %v，错误 %v", src.calls, err)
	}
}
