package pagedto

import json "go_wp/pkg/jsonx"

type CreateReq struct {
	ProjectID         string  `json:"projectId" form:"projectId" binding:"required"`
	Kind              string  `json:"kind" form:"kind" binding:"required"`
	ContentTargetType string  `json:"contentTargetType" form:"contentTargetType"`
	ContentTargetID   *string `json:"contentTargetId" form:"contentTargetId"`
	// SourceArticleID 是只读出处：由内容模块在「文章复制为独立页面」时传入，
	// 仅创建时落库，不参与绑定/版本/发布；页面后台创建表单不暴露它。
	SourceArticleID *string `json:"sourceArticleId" form:"sourceArticleId"`
	DraftPath       string  `json:"draftPath" form:"draftPath" binding:"required"`

	DraftDocument json.RawMessage `json:"draftDocument" form:"draftDocument"`

	BlueprintID string `json:"blueprintId" form:"blueprintId"`
}

type SaveDraftReq struct {
	ID              string          `json:"id" form:"id" binding:"required"`
	ExpectedVersion int64           `json:"expectedVersion" form:"expectedVersion"`
	DraftPath       string          `json:"draftPath" form:"draftPath" binding:"required"`
	DraftDocument   json.RawMessage `json:"draftDocument" form:"draftDocument" binding:"required"`
}

type ListReq struct {
	ProjectID string `form:"projectId" json:"projectId" binding:"required"`
	ThemeID   string `form:"themeId" json:"themeId"`

	Lang string `form:"lang" json:"lang"`

	LangState string `form:"state" json:"state"`

	ActionTargetsOnly bool `form:"actionTargetsOnly" json:"actionTargetsOnly"`
}

type PageListQueryReq struct {
	Project string `form:"project"`
	Lang    string `form:"lang"`
	State   string `form:"state"`
}

type DetailReq struct {
	ProjectID string `form:"projectId" json:"projectId" binding:"required"`
	ID        string `form:"id" json:"id" binding:"required"`
}

// PageDetailPageQueryReq 是后台页面详情页查询参数，兼容 project 与 projectId 两种参数名。
type PageDetailPageQueryReq struct {
	Project   string `form:"project"`
	ProjectID string `form:"projectId"`
	ID        string `form:"id" binding:"required"`
}

type RevisionReq struct {
	PageID string `form:"pageId" json:"pageId" binding:"required"`
}

type DeleteReq struct {
	ID string `json:"id" form:"id" binding:"required"`
}

// ArticleCopyListReq 是「按来源文章列出独立页副本」的查询串。
type ArticleCopyListReq struct {
	ProjectID string `form:"projectId" json:"projectId" binding:"required"`
	ArticleID string `form:"articleId" json:"articleId" binding:"required"`
}

// PageTranslationsQueryReq 是翻译工作台页面的查询串。
type PageTranslationsQueryReq struct {
	PageID string `form:"pageId"`
	Lang   string `form:"lang"`
	Filter string `form:"filter"`
}

// TranslationMissQueryReq 是内容缺译报告页的查询串。
type TranslationMissQueryReq struct {
	Project string `form:"project"`
}
