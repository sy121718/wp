package contentdto

import (
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

// ArticleTranslationRow 是文章译文行：字段名与词条 key 都交给模板取词。
type ArticleTranslationRow struct {
	Context string
	Field   string

	FieldKey      string
	FieldFallback string
	Source        string
	SourceHash    string
	Target        string
	Engine        string
	Translated    bool

	Rich bool
}

// ArticleTranslationGroup 是一篇文章的译文分组。
type ArticleTranslationGroup struct {
	Key        string
	EntityType string
	EntityID   string
	Title      string
	Subtitle   string
	Rows       []ArticleTranslationRow
}

// TranslationLangOption 是译文页的语言选项。
type TranslationLangOption struct {
	Code   string
	Label  string
	Active bool
}

// ArticleTranslationsData 是文章译文页的渲染数据。
type ArticleTranslationsData struct {
	Title      string
	Menu       string
	Lang       string
	Keyword    string
	Page       int
	Limit      int
	ProjectID  string
	HasData    bool
	Pagination pagination.Page
	Langs      []TranslationLangOption
	Groups     []ArticleTranslationGroup
	RowCount   int
	Done       int
	Total      int
	Saved      bool
	SavedNote  string
	Errors     []facing.Msg
}

// SourceOf 按语境与原文哈希找到对应的译文行。
func (d *ArticleTranslationsData) SourceOf(contextName, hash string) (ArticleTranslationRow, bool) {
	for _, g := range d.Groups {
		for _, r := range g.Rows {
			if r.Context == contextName && r.SourceHash == hash {
				return r, true
			}
		}
	}
	return ArticleTranslationRow{}, false
}
