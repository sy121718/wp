package pagedto

import json "go_wp/pkg/jsonx"

type CreateReq struct {
	ProjectID         string  `json:"projectId" form:"projectId" binding:"required"`
	SiteID            string  `json:"siteId" form:"siteId" doc:"可选站点 ID；留空时自动使用工程默认站点"`
	Kind              string  `json:"kind" form:"kind" binding:"required" doc:"页面类型：独立页面用 home/archive/search/not_found（配合 contentTargetType=none，不传 contentTargetId）；绑定内容实体用 page/article/tag（需同时传 contentTargetType 同值与 contentTargetId）"`
	ContentTargetType string  `json:"contentTargetType" form:"contentTargetType" doc:"内容绑定类型：独立页用 none（留空时自动按 none 归一化）；绑定内容页用 page/article/tag"`
	ContentTargetID   *string `json:"contentTargetId" form:"contentTargetId" doc:"绑定内容实体 ID（仅 kind 为 page/article/tag 时必填，独立页留空）"`
	// SourceArticleID 是只读出处：由内容模块在「文章复制为独立页面」时传入，
	// 仅创建时落库，不参与绑定/版本/发布；页面后台创建表单不暴露它。
	SourceArticleID *string `json:"sourceArticleId" form:"sourceArticleId"`
	DraftPath       string  `json:"draftPath" form:"draftPath" binding:"required" doc:"草稿路径，以 / 开头，例如 /back-to-school"`

	DraftDocument json.RawMessage `json:"draftDocument" form:"draftDocument" doc:"可选画布文档 JSON（留空且未传 blueprintId 时初始化为空白文档）"`

	BlueprintID string `json:"blueprintId" form:"blueprintId" doc:"可选蓝图 ID；提供时基于蓝图初始化画布文档"`
}

type SaveDraftReq struct {
	ID              string          `json:"id" form:"id" binding:"required"`
	ExpectedVersion int64           `json:"expectedVersion" form:"expectedVersion"`
	DraftPath       string          `json:"draftPath" form:"draftPath" binding:"required"`
	DraftDocument   json.RawMessage `json:"draftDocument" form:"draftDocument" binding:"required"`
}

type ListReq struct {
	ProjectID string `form:"projectId" json:"projectId" binding:"required"`
	SiteID    string `form:"siteId" json:"siteId"`
	ThemeID   string `form:"themeId" json:"themeId"`

	Lang string `form:"lang" json:"lang"`

	LangState string `form:"state" json:"state"`

	ActionTargetsOnly bool `form:"actionTargetsOnly" json:"actionTargetsOnly"`

	Keyword  string   `form:"keyword" json:"keyword"`
	Status   string   `form:"-" json:"status"`
	Statuses []string `form:"status" json:"statuses"`
	Page     int      `form:"page" json:"page"`
	Limit    int      `form:"limit" json:"limit"`
}

type PageListQueryReq struct {
	Project   string   `form:"project"`
	ProjectID string   `form:"projectId"`
	Site      string   `form:"site"`
	SiteID    string   `form:"siteId"`
	Lang      string   `form:"lang"`
	State     string   `form:"state"`
	Keyword   string   `form:"keyword"`
	Status    string   `form:"-" `
	Statuses  []string `form:"status"`
	Page      int      `form:"page"`
	Limit     int      `form:"limit"`
}

// PagesStaleQueryReq 是全站待重建清单页的筛选与分页查询参数。
type PagesStaleQueryReq struct {
	Project string `form:"project"`
	Keyword string `form:"keyword"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

// PagesStaleRebuildFormReq 是全站待重建清单的批量/按工程重建表单参数。
type PagesStaleRebuildFormReq struct {
	Keyword   string   `form:"keyword"`
	ProjectID string   `form:"projectId"`
	All       bool     `form:"all"`
	IDs       []string `form:"ids" binding:"omitempty,dive,uuid"`
}

// PageBulkPublishFormReq 是页面列表批量发布表单的原生绑定参数。
type PageBulkPublishFormReq struct {
	IDs []string `form:"ids"`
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

// SiteDraftsReq 明确要求单个站点，不能回退到工程全部页面。
type SiteDraftsReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	SiteID    string `form:"siteId" binding:"required,uuid"`
}
