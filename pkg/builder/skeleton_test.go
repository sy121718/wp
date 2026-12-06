package builder

import (
	"context"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
)

func TestInferAndGenerateSkeletonCompiles(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	fields := InferSkeletonFields("catalog_item", []string{
		"title", "subtitle", "price", "defaultImage", "description", "attributes", "url",
	})
	if len(fields) < 6 {
		t.Fatalf("应推断出至少 6 个语义字段，实际 %+v", fields)
	}

	page, raw, err := GenerateSkeleton("catalog_item", fields)
	if err != nil {
		t.Fatalf("GenerateSkeleton 失败: %v", err)
	}
	if len(raw) == 0 || page == nil || len(page.Root) == 0 {
		t.Fatal("生成的骨架文档不能为空")
	}

	reg := core.NewEntitySourceRegistry()
	if err := reg.Register(&stubDynSource{
		typ:    "catalog_item",
		fields: []string{"title", "subtitle", "price", "defaultImage", "description", "attributes", "url"},
		items: map[string]map[string]string{
			"item-1": {
				"catalog_item.title":        "中立骨架商品",
				"catalog_item.subtitle":     "双栏排版测试",
				"catalog_item.price":        "199.00",
				"catalog_item.defaultImage": "https://example.test/cover.jpg",
				"catalog_item.description":  "<p>图文详情</p>",
				"catalog_item.attributes":   `[{"label":"规格","value":"标准版"}]`,
				"catalog_item.url":          "/items/item-1",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	resolver, err := reg.ResolverFor(context.Background(), "catalog_item", "item-1")
	if err != nil {
		t.Fatal(err)
	}
	cp, err := Compile(page, WithComponentSet(set), WithEntitySourceRegistry(reg), WithContentResolver(resolver))
	if err != nil {
		t.Fatalf("骨架编译失败: %v", err)
	}
	for _, want := range []string{"中立骨架商品", "双栏排版测试", "¥199.00", "https://example.test/cover.jpg", "图文详情", "标准版", "/items/item-1"} {
		if !strings.Contains(cp.HTML, want) {
			t.Fatalf("骨架渲染产物缺少 %q:\n%s", want, cp.HTML)
		}
	}
}
