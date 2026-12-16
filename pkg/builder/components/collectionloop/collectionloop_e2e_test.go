package collectionloop_test

import (
	"context"
	"strings"
	"testing"

	_ "go_wp/internal/builder/extensions/addtocart"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type productCollection struct{ items []map[string]any }

func (c productCollection) ResolveCollection(_ context.Context, _ string, _ map[string]string) ([]map[string]any, error) {
	return c.items, nil
}

type productContent struct{}

func (productContent) ResolveString(field string) (string, error) {
	switch field {
	case "product.options":
		return "[]", nil
	case "product.variants":
		return `[{"id":"v1","enabled":true,"sku":"SKU-1","price":"199"}]`, nil
	default:
		return "", nil
	}
}

func node(id, typ, props string) *core.Node {
	return &core.Node{ID: id, Type: typ, Props: json.RawMessage(props)}
}

// 端到端：collectionLoop 绑定商品集合，用 container/image/heading/text/badge/addToCart
// 原子块自由拼出商品标题、主图、价格与加购按钮。
func TestCollectionLoopFreeCardWithAtomicBlocks(t *testing.T) {
	imageNode := node("main-img", "core.image", `{"src":{"desktop":""},"alt":"商品图"}`)
	imageNode.Bindings = map[string]core.PropBinding{"src": {Field: "item.image"}}
	headingNode := node("card-title", "core.heading", `{"text":"占位标题","tag":"h3"}`)
	headingNode.Bindings = map[string]core.PropBinding{"text": {Field: "item.title"}}
	priceNode := node("card-price", "core.text", `{"mode":"plaintext","text":"占位价格"}`)
	priceNode.Bindings = map[string]core.PropBinding{"text": {Field: "item.price"}}
	badgeNode := node("card-badge", "core.badge", `{"text":"占位标签"}`)
	badgeNode.Bindings = map[string]core.PropBinding{"text": {Field: "item.comparePrice"}}
	cartNode := node("card-cart", "core.addToCart", `{"label":"加入购物车"}`)
	body := node("card", "core.container", `{"tag":"div"}`)
	body.Children = []*core.Node{imageNode, headingNode, priceNode, badgeNode, cartNode}
	loop := node("loop", "core.collectionLoop", `{"source":"content:product","columns":2}`)
	loop.Children = []*core.Node{body}

	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root:     []*core.Node{loop},
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	collection := productCollection{items: []map[string]any{{
		"id":           "prod-1",
		"name":         "亚麻手提包",
		"price":        "199.00",
		"comparePrice": "299.00",
		"images":       []any{"https://example.test/bag.jpg"},
		"variants":     `[{"id":"v1","enabled":true}]`,
		"url":          "/shop/bag",
	}}}
	compiled, err := builder.Compile(page,
		builder.WithComponentSet(set),
		builder.WithCollectionResolver(collection),
		builder.WithContentResolver(productContent{}),
		builder.WithProjectID("proj-1"),
		builder.WithArchiveEntity("product", "prod-current"))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	html := compiled.HTML
	for _, want := range []string{"亚麻手提包", "https://example.test/bag.jpg", "199.00", "299.00", "sky-cart-add-btn", "加入购物车"} {
		if !strings.Contains(html, want) {
			t.Errorf("商品卡片输出缺少 %q:\n%s", want, html)
		}
	}
	if !strings.Contains(html, "sky-loop-item") {
		t.Errorf("循环项外壳缺失:\n%s", html)
	}
}

// 端到端：文章集合的标准字段 title/url/excerpt/image/date 可直接用 item.* 绑定。
func TestCollectionLoopArticleStandardFields(t *testing.T) {
	mk := func(id, props, field string) *core.Node {
		n := node(id, "core.text", props)
		n.Bindings = map[string]core.PropBinding{"text": {Field: field}}
		return n
	}
	body := node("card", "core.container", `{"tag":"div"}`)
	body.Children = []*core.Node{
		mk("t", `{"mode":"plaintext","text":"x"}`, "item.title"),
		mk("e", `{"mode":"plaintext","text":"x"}`, "item.excerpt"),
		mk("u", `{"mode":"plaintext","text":"x"}`, "item.url"),
		mk("i", `{"mode":"plaintext","text":"x"}`, "item.image"),
		mk("d", `{"mode":"plaintext","text":"x"}`, "item.date"),
	}
	loop := node("loop", "core.collectionLoop", `{"source":"content:article"}`)
	loop.Children = []*core.Node{body}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root:     []*core.Node{loop},
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	collection := productCollection{items: []map[string]any{{
		"title":         "第一篇文章",
		"excerpt":       "文章摘要内容",
		"url":           "/article/first",
		"featuredImage": "https://example.test/cover.jpg",
		"publishedAt":   "2026-01-02",
	}}}
	compiled, err := builder.Compile(page,
		builder.WithComponentSet(set),
		builder.WithCollectionResolver(collection),
		builder.WithContentResolver(productContent{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	for _, want := range []string{"第一篇文章", "文章摘要内容", "/article/first", "https://example.test/cover.jpg", "2026-01-02"} {
		if !strings.Contains(compiled.HTML, want) {
			t.Errorf("文章卡片缺少 %q:\n%s", want, compiled.HTML)
		}
	}
}
