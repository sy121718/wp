package collectionloop

import (
	"testing"

	"go_wp/pkg/builder/core"
)

func TestArchiveEntityAutoInjectsProductFilter(t *testing.T) {
	cases := []struct {
		name     string
		archType string
		archID   string
		source   string
		wantKey  string
	}{
		{"商品分类归档", "product_category", "cat-1", "content:product", "categoryId"},
		{"商品品牌归档", "product_brand", "brand-1", "content:product", "brandId"},
		{"商品标签归档", "product_tag", "tag-1", "content:product", "tagId"},
		{"文章分类归档", "article_category", "acat-1", "content:article", "categoryId"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &core.RenderContext{}
			ctx.SetArchiveEntity(tc.archType, tc.archID)
			got, _ := filterOf(&Props{Source: tc.source}, ctx, tc.source)
			if got[tc.wantKey] != tc.archID {
				t.Fatalf("filter[%q] = %q, want %q (full=%v)", tc.wantKey, got[tc.wantKey], tc.archID, got)
			}
		})
	}
}

func TestArchiveEntityDoesNotOverrideExplicitFilter(t *testing.T) {
	ctx := &core.RenderContext{}
	ctx.SetArchiveEntity("product_brand", "brand-auto")
	got, _ := filterOf(&Props{
		Source: "content:product",
		Filter: map[string]string{"brandId": "brand-explicit"},
	}, ctx, "content:product")
	if got["brandId"] != "brand-explicit" {
		t.Fatalf("显式筛选被覆盖: got=%v", got)
	}
}
