package contentservice

import (
	"context"
	"testing"
)

func TestCollectionSchemasArticleCategoryFilter(t *testing.T) {
	s := &Service{}
	schemas, err := s.CollectionSchemas(context.Background())
	if err != nil {
		t.Fatalf("CollectionSchemas: %v", err)
	}

	idx := -1
	for i := range schemas {
		if schemas[i].Source == "content:article" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("集合目录缺 content:article: %+v", schemas)
	}
	article := schemas[idx]

	if len(article.Filters) != 3 || article.Filters[0].Key != "category" || article.Filters[1].Key != "categoryId" || article.Filters[2].Key != "categorySlug" {
		t.Fatalf("文章集合应声明 category / categoryId / categorySlug 过滤: %+v", article.Filters)
	}
	if len(article.OrderBy) != 2 || article.OrderBy[0] != "newest" || article.OrderBy[1] != "oldest" {
		t.Fatalf("文章集合排序应为 newest/oldest: %+v", article.OrderBy)
	}

	hasCategory := false
	for _, f := range article.Fields {
		if f == "category" {
			hasCategory = true
		}
	}
	if !hasCategory {
		t.Fatalf("文章集合字段应含 category: %v", article.Fields)
	}
}

func TestFilterValueMatchesScalarAndArray(t *testing.T) {
	if !filterValueMatches("评测", "评测") {
		t.Fatal("标量应等值命中")
	}
	if filterValueMatches("评测", "教程") {
		t.Fatal("标量不等值不应命中")
	}
	if !filterValueMatches([]any{"评测", "教程"}, "教程") {
		t.Fatal("数组值应按包含命中")
	}
	if filterValueMatches([]any{"评测", "教程"}, "新闻") {
		t.Fatal("数组不含目标值不应命中")
	}
	if !filterValueMatches([]string{"评测", "教程"}, "评测") {
		t.Fatal("字符串数组应按包含命中")
	}
	if filterValueMatches([]any{}, "评测") {
		t.Fatal("空数组不应命中")
	}
}

func TestMatchFilterMultiCategory(t *testing.T) {
	data := map[string]any{
		"categoryId":    "cat-1",
		"category":      "新闻",
		"categorySlug":  "news",
		"categoryIds":   []any{"cat-1", "cat-2"},
		"categories":    []any{"新闻", "教程"},
		"categorySlugs": []any{"news", "guides"},
	}
	if !matchFilter(data, map[string]string{"categoryId": "cat-2"}) {
		t.Fatal("categoryId 应命中多分类 categoryIds 中的第二个分类")
	}
	if !matchFilter(data, map[string]string{"categorySlug": "guides"}) {
		t.Fatal("categorySlug 应命中多分类 categorySlugs 中的第二个 slug")
	}
	if !matchFilter(data, map[string]string{"category": "教程"}) {
		t.Fatal("category 应命中多分类 categories 中的第二个名称")
	}
	if matchFilter(data, map[string]string{"categoryId": "cat-3"}) {
		t.Fatal("不属于文章的分类不应命中")
	}
}

func TestArticleNeighborJSON(t *testing.T) {
	s := &Service{}
	if raw := s.articleNeighborJSON(context.Background(), "", nil, "zh-CN"); raw != "" {
		t.Fatalf("空实体应返回空串，实际 %q", raw)
	}
}

func TestURLKindOfEntityType(t *testing.T) {
	cases := []struct{ entityType, want string }{
		{"article", "article"},
		{"product", "product"},
		{"category", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := urlKindOfEntityType(c.entityType); got != c.want {
			t.Fatalf("urlKindOfEntityType(%q) = %q，期望 %q", c.entityType, got, c.want)
		}
	}
}
