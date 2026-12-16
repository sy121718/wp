package productlist

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestProductListQuickViewPropsAndTemplate(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root: []*core.Node{{
			ID: "pl1", Type: Type,
			Props: json.RawMessage(`{"dataMode":"collection","collectionSource":"content:product","quickView":true,"quickViewLabel":"快速看看"}`),
		}},
	}
	src := &fakeCollection{items: []map[string]any{{
		"id":        "p1",
		"name":      "亚麻手提包",
		"price":     "199.00",
		"images":    []any{"https://example.test/bag.jpg"},
		"url":       "/shop/bag",
		"tags":      []any{"新品"},
		"createdAt": 1767225600000,
	}}}
	compiled, err := builder.Compile(page,
		builder.WithComponentSet(set),
		builder.WithCollectionResolver(src),
		builder.WithProjectID("proj-1"))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	html := compiled.HTML
	for _, want := range []string{
		"data-quick-view-dialog", "data-quick-view", "data-quick-view-close",
		"data-quick-view-image", "data-quick-view-title", "data-quick-view-price",
		"data-quick-view-link", "快速看看", "data-quick-view-card",
		"data-quick-title=\"亚麻手提包\"", `data-quick-image="https://example.test/bag.jpg"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Quick-View 输出缺少 %q:\n%s", want, html)
		}
	}
	registered := false
	for _, block := range core.OwnedEnhanceBlocks() {
		for _, fn := range block.Fns {
			if fn == "initProductQuickView" {
				registered = true
			}
		}
	}
	if !registered {
		t.Fatal("initProductQuickView 增强块未注册")
	}
}

func TestProductListQuickViewOffByDefault(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root: []*core.Node{{
			ID: "pl1", Type: Type,
			Props: json.RawMessage(`{"dataMode":"collection","collectionSource":"content:product"}`),
		}},
	}
	compiled, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCollectionResolver(&fakeCollection{}))
	if err != nil {
		t.Fatalf("Compile 失败: %v", err)
	}
	if strings.Contains(compiled.HTML, "data-quick-view") {
		t.Fatalf("未开启 Quick-View 不应输出预览弹窗:\n%s", compiled.HTML)
	}
}
