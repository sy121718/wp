package unit

import (
	"context"
	"testing"

	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/builder/core"
)

// 分类过滤在 model 层走 jsonb 谓词（等值 OR 数组包含），service 层再按同一语义校验一次。
func TestResolveCollectionCategoryFilterSupportsArrayValues(t *testing.T) {
	svc := newService(t)
	if svc == nil {
		return
	}
	ctx := core.WithBuildProjectID(context.Background(), testProjectID)

	create := func(slug string, data map[string]any) {
		t.Helper()
		if _, err := svc.Create(ctx, &contentdto.CreateReq{
			ProjectID: testProjectID, EntityType: "article", Slug: slug, Data: data,
		}); err != nil {
			t.Fatalf("创建内容失败: %v", err)
		}
	}
	create("category-scalar", map[string]any{"title": "甲", "category": "评测"})
	create("category-other", map[string]any{"title": "乙", "category": "教程"})
	create("category-array", map[string]any{"title": "丙", "category": []string{"评测", "专题"}})
	create("category-none", map[string]any{"title": "丁"})

	scalar, err := svc.ResolveCollection(ctx, "content:article", map[string]string{"category": "评测"})
	if err != nil {
		t.Fatalf("按分类解析集合失败: %v", err)
	}
	if len(scalar) != 2 {
		t.Fatalf("单值相等与数组包含都应命中，期望 2 条: %+v", scalar)
	}

	arrayOnly, err := svc.ResolveCollection(ctx, "content:article", map[string]string{"category": "专题"})
	if err != nil {
		t.Fatalf("按数组内元素解析集合失败: %v", err)
	}
	if len(arrayOnly) != 1 || arrayOnly[0]["slug"] != "category-array" {
		t.Fatalf("数组值应按包含命中 category-array: %+v", arrayOnly)
	}

	none, err := svc.ResolveCollection(ctx, "content:article", map[string]string{"category": "新闻"})
	if err != nil {
		t.Fatalf("空结果不应报错: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("不应命中任何条目: %+v", none)
	}
}
