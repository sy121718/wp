package articlelist

import (
	"context"
	"testing"

	"go_wp/pkg/builder/core"
)

type ctxArtContent map[string]string

func (s ctxArtContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

type ctxArtCol struct {
	gotFilter map[string]string
	items     []map[string]any
}

func (c *ctxArtCol) ResolveCollection(_ context.Context, _ string, filter map[string]string) ([]map[string]any, error) {
	c.gotFilter = map[string]string{}
	for k, v := range filter {
		c.gotFilter[k] = v
	}
	return c.items, nil
}

func TestBuildViewCategoryCurrentFiltersAndExcludesSelf(t *testing.T) {
	p := &Props{
		DataMode:         DataModeCollection,
		CollectionSource: SourceArticle,
		Category:         "current",
	}
	col := &ctxArtCol{
		items: []map[string]any{
			{"id": "art-cur", "slug": "current-post", "title": "当前文章", "category": "guides"},
			{"id": "art-2", "slug": "next-post", "title": "同分类推荐一", "category": "guides"},
			{"id": "art-3", "slug": "third-post", "title": "同分类推荐二", "category": "guides"},
		},
	}
	ctx := &core.RenderContext{
		Content: ctxArtContent{
			"article.id":       "art-cur",
			"article.slug":     "current-post",
			"article.category": "guides",
		},
		Collection: col,
	}
	v, err := BuildView(alNodeOf(t, p), p, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if col.gotFilter["category"] != "guides" {
		t.Fatalf("期望将 category=current 解析为 guides，实际 %v", col.gotFilter)
	}
	if got := alTitles(v); len(got) != 2 || got[0] != "同分类推荐一" || got[1] != "同分类推荐二" {
		t.Fatalf("期望剔除当前文章并保留同分类文章，实际 %v", got)
	}

	// 无 article.category 时，不传字面量 "current" 给后端集合查询
	colNoCat := &ctxArtCol{items: []map[string]any{{"id": "art-9", "title": "兜底文章"}}}
	v2, err := BuildView(alNodeOf(t, p), p, &core.RenderContext{Content: ctxArtContent{"article.id": "art-cur"}, Collection: colNoCat})
	if err != nil {
		t.Fatalf("BuildView(no cat): %v", err)
	}
	if _, exists := colNoCat.gotFilter["category"]; exists {
		t.Fatalf("article.category 为空时不得透传字面量 current: %v", colNoCat.gotFilter)
	}
	if len(v2.Cards) != 1 || v2.Cards[0].Title != "兜底文章" {
		t.Fatalf("预期返回兜底文章，实际 %+v", v2.Cards)
	}
}
