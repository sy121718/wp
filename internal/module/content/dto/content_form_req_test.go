package contentdto

import (
	"strings"
	"testing"
)

// TestArticleFormDataFallsBackForEmptySEO：SEO 三项留空时按标题 / 摘要 / 正文自动兜底，
// 这是编辑者「不填也不会掉出搜索展示信息」的保证。
func TestArticleFormDataFallsBackForEmptySEO(t *testing.T) {
	form := &ArticleFormReq{
		Title:   "行业资讯",
		Excerpt: "本周行业动态",
		Body:    "正文里反复提到关键词：供应链",
	}
	form.Normalize()
	data := form.Data()
	if got := data["seoTitle"]; got != "行业资讯" {
		t.Fatalf("seoTitle 应回退标题，实际 %v", got)
	}
	if got := data["seoDescription"]; got != "本周行业动态" {
		t.Fatalf("seoDescription 应回退摘要，实际 %v", got)
	}
	if got, _ := data["focusKeyword"].(string); strings.TrimSpace(got) == "" {
		t.Fatalf("focusKeyword 应从标题与正文自动推导，实际 %v", data["focusKeyword"])
	}
}

// TestArticleFormDataKeepsExplicitSEO：显式填写优先，不被标题 / 摘要覆盖。
func TestArticleFormDataKeepsExplicitSEO(t *testing.T) {
	form := &ArticleFormReq{
		Title:          "行业资讯",
		Excerpt:        "本周行业动态",
		SEOTitle:       "  供应链周报  ",
		SEODescription: "  供应商与库存动态  ",
		FocusKeyword:   "供应链",
	}
	form.Normalize()
	data := form.Data()
	if got := data["seoTitle"]; got != "供应链周报" {
		t.Fatalf("seoTitle 应保留显式输入（含去空白），实际 %v", got)
	}
	if got := data["seoDescription"]; got != "供应商与库存动态" {
		t.Fatalf("seoDescription 应保留显式输入，实际 %v", got)
	}
	if got := data["focusKeyword"]; got != "供应链" {
		t.Fatalf("focusKeyword 应保留显式输入，实际 %v", got)
	}
}

// TestArticleFormNormalizeTrimsSEOSpaces：三字段都参与归一化，避免把空格写进库。
func TestArticleFormNormalizeTrimsSEOSpaces(t *testing.T) {
	form := &ArticleFormReq{
		Title:          "标题",
		SEOTitle:       "\t SEO 标题 \n",
		SEODescription: "  描述  ",
		FocusKeyword:   "  关键词 ",
	}
	form.Normalize()
	if form.SEOTitle != "SEO 标题" || form.SEODescription != "描述" || form.FocusKeyword != "关键词" {
		t.Fatalf("SEO 字段未修剪空白：%q / %q / %q", form.SEOTitle, form.SEODescription, form.FocusKeyword)
	}
}

// TestArticleCategoryFormDataWritesParentAndSEO：分类表单把 parentId 与 SEO 兜底一起写进 data，
// 层级与搜索展示字段都由同一次提交落库。
func TestArticleCategoryFormDataWritesParentAndSEO(t *testing.T) {
	form := &ArticleCategoryFormReq{
		Title:       "厂商动态",
		Description: "厂商新闻",
		ParentID:    " parent-1 ",
		SortOrder:   "3",
	}
	if err := form.Validate(); err != nil {
		t.Fatalf("分类表单校验失败：%v", err)
	}
	data := form.Data()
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
