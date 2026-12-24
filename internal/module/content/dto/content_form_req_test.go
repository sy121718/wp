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
