package contentservice

import (
	"testing"

	contentdto "go_wp/internal/module/content/dto"
)

// TestArticleCategoryFormDataWritesParentAndSEO：分类表单把 parentId 与 SEO 兜底一起写进 data，
// 层级与搜索展示字段都由同一次提交落库。
func TestArticleCategoryFormDataWritesParentAndSEO(t *testing.T) {
	form := &contentdto.ArticleCategoryFormReq{
		Title:       "厂商动态",
		Description: "厂商新闻",
		ParentID:    " parent-1 ",
		SortOrder:   "3",
	}
	if err := form.Validate(); err != nil {
		t.Fatalf("分类表单校验失败：%v", err)
	}
	data := ArticleCategoryData(form)
	if got := data["parentId"]; got != "parent-1" {
		t.Fatalf("parentId 应去空白后写入，实际 %v", got)
	}
	if got := data["seoTitle"]; got != "厂商动态" {
		t.Fatalf("分类 seoTitle 应回退名称，实际 %v", got)
	}
	if got := data["seoDescription"]; got != "厂商新闻" {
		t.Fatalf("分类 seoDescription 应回退简介，实际 %v", got)
	}
	if got := data["sortOrder"]; got != 3 {
		t.Fatalf("sortOrder 应写整数，实际 %v", got)
	}
}
