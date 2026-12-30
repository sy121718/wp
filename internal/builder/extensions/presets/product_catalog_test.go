package presets

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

type presetProducts struct{}

func (presetProducts) ResolveCollection(_ context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	if source != "content:product" || filter["status"] != "published" {
		return nil, fmt.Errorf("预设应读取已发布商品，收到 %s %v", source, filter)
	}
	return []map[string]any{{
		"id": "mug", "name": "陶瓷马克杯", "url": "/products/mug", "priceRange": "89",
		"images": []any{"/static/img/store/prod-ceramic-mug.webp"}, "tags": `["陶瓷"]`, "brandName": "山间",
	}}, nil
}

func TestProductCatalogPresets(t *testing.T) {
	set := presetComponentSet(t)
	metadata := make(map[string]BusinessPreset)
	for _, m := range BusinessPresets() {
		metadata[m.PresetKey] = m
	}
	for _, tc := range []struct{ key, heading, feature string }{
		{"commerce.product-market", "全部商品", "--catalog-author-columns: 2"},
		{"commerce.product-gallery", "品牌橱窗", `data-quick-title="陶瓷马克杯"`},
		{"commerce.product-directory", "产品选型", `class="sky-product-list-tag">陶瓷<`},
		{"commerce.product-lookbook", "新品画册", `data-quick-title="陶瓷马克杯"`},
		{"commerce.product-shelves", "品牌货架", "山间"},
		{"commerce.product-pricefinder", "按价选购", "sky-product-list-filter-price"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			m := metadata[tc.key]
			if m.Kind != PresetKindBlock || m.Category != "commerce" || !strings.Contains(m.Label, "商品中心") {
				t.Fatalf("工作台缺少商品区块入口 %s", tc.key)
			}
			raw, err := (BusinessPresetRegistry{}).ResolvePreset(t.Context(), m.PresetKey, m.PresetVersion)
			if err != nil {
				t.Fatal(err)
			}
			page, err := builder.ParsePage(raw)
			if err != nil {
				t.Fatal(err)
			}
			for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
				result, err := builder.Compile(page, builder.WithCompileMode(mode), builder.WithComponentSet(set),
					builder.WithProjectID("p1"), builder.WithCollectionResolver(presetProducts{}))
				if err != nil {
					t.Fatal(err)
				}
				doc, err := builder.RenderDocument(result)
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{tc.heading, tc.feature, `href="/products/mug"`, "陶瓷马克杯", "prod-ceramic-mug.webp",
					"data-catalog-search-form", "data-catalog-sort-current", `data-panel-size=`, `data-catalog-query="orderBy=priceAsc`} {
					if !strings.Contains(doc, want) {
						t.Errorf("模式 %v 缺少 %q", mode, want)
					}
				}
			}
		})
	}
}

type presetProductFields map[string]string

func (fields presetProductFields) ResolveString(key string) (string, error) {
	return fields[key], nil
}

func TestProductSelectionPresets(t *testing.T) {
	set := presetComponentSet(t)
	fields := presetProductFields{
		"product.name":         "海盐釉手冲杯",
		"product.priceRange":   "89 ~ 109",
		"product.description":  "<p>高温烧制的杯身。</p>",
		"product.defaultImage": "/static/img/store/prod-ceramic-mug.webp",
		"product.images":       `["/static/img/store/mug-detail.webp"]`,
		"product.options":      `[{"key":"color","name":"釉色","values":[{"key":"red","label":"赤陶"},{"key":"blue","label":"靛蓝"}]}]`,
		"product.variants":     `[{"id":"var-1","sku":"A","price":"89","enabled":true,"options":{"color":"red"}},{"id":"var-2","sku":"B","price":"109","enabled":true,"options":{"color":"blue"}}]`,
		"product.specs":        `[{"name":"容量","value":"350ml"}]`,
	}
	presets := map[string]BusinessPreset{}
	for _, meta := range BusinessPresets() {
		presets[meta.PresetKey] = meta
	}
	for _, tc := range []struct{ key, layout string }{
		{"commerce.product-detail-diptych", "grid2"},
		{"commerce.product-detail-triptych", "left"},
		{"commerce.product-detail-handbook", "combined"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			m := presets[tc.key]
			if m.Kind != PresetKindTemplate || m.EntityType != "product" || m.TemplateRole != "detail" {
				t.Fatal("缺少商品详情模板入口")
			}
			raw, err := (BusinessPresetRegistry{}).ResolvePreset(t.Context(), m.PresetKey, m.PresetVersion)
			if err != nil {
				t.Fatal(err)
			}
			page, err := builder.ParsePage(raw)
			if err != nil {
				t.Fatal(err)
			}
			for _, mode := range []builder.CompileMode{builder.CompileModePreview, builder.CompileModePublish} {
				result, err := builder.Compile(page, builder.WithCompileMode(mode), builder.WithComponentSet(set), builder.WithProjectID("p1"), builder.WithContentResolver(fields), builder.WithArchiveEntity("product", "mug"))
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{`data-thumb-pos="` + tc.layout + `"`, "海盐釉手冲杯", "89 ~ 109", "高温烧制的杯身", "350ml", "赤陶", "靛蓝", "data-add-to-cart", `data-variant-picker="selector"`} {
					if !strings.Contains(result.HTML, want) {
						t.Errorf("模式 %v 缺少 %q", mode, want)
					}
				}
			}
		})
	}
}
