package collectionloop

import (
	"testing"

	"go_wp/pkg/builder/core"
)

func TestNormalizeCollectionItemsArticleAndProductAliases(t *testing.T) {
	articles := normalizeCollectionItems("article", []map[string]any{{
		"title":         "文章",
		"featuredImage": "https://example.test/a.jpg",
		"publishedAt":   "2026-02-03",
	}})
	if got := core.ItemFieldText(articles[0], "image"); got != "https://example.test/a.jpg" {
		t.Fatalf("文章 image 别名 = %q", got)
	}
	if got := core.ItemFieldText(articles[0], "date"); got != "2026-02-03" {
		t.Fatalf("文章 date 别名 = %q", got)
	}
	products := normalizeCollectionItems("product", []map[string]any{{
		"name":     "商品",
		"images":   []any{"https://example.test/p.jpg"},
		"minPrice": float64(59),
	}})
	if got := core.ItemFieldText(products[0], "title"); got != "商品" {
		t.Fatalf("商品 title 别名 = %q", got)
	}
	if got := core.ItemFieldText(products[0], "image"); got != "https://example.test/p.jpg" {
		t.Fatalf("商品 image 别名 = %q", got)
	}
	if got := core.ItemFieldText(products[0], "price"); got != "59" {
		t.Fatalf("商品 price 别名 = %q", got)
	}
}

func TestItemScopeNestedAndSliceFields(t *testing.T) {
	item := map[string]any{
		"product": map[string]any{"title": "嵌套标题"},
		"images": []any{
			map[string]any{"url": "https://example.test/1.jpg"},
			map[string]any{"url": "https://example.test/2.jpg"},
		},
	}
	scope := core.ItemScope{Item: item, Prefix: "product"}
	if got, _ := scope.ResolveString("item.product.title"); got != "嵌套标题" {
		t.Fatalf("item.product.title = %q", got)
	}
	if got, _ := scope.ResolveString("product.title"); got != "嵌套标题" {
		t.Fatalf("product.title 应走前缀绑定 = %q", got)
	}
	if got, _ := scope.ResolveString("item.images.0.url"); got != "https://example.test/1.jpg" {
		t.Fatalf("数组下标解析 = %q", got)
	}
	if got, _ := scope.ResolveString("item.images[1].url"); got != "https://example.test/2.jpg" {
		t.Fatalf("方括号下标解析 = %q", got)
	}
	if got := core.ItemFieldText(item, "images.*.url"); got != "https://example.test/1.jpg" {
		t.Fatalf("切片遍历输出首值 = %q", got)
	}
}
