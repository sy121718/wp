package contentdto

import "strings"

// ArticleListQuery 是文章列表页的查询串参数。
type ArticleListQuery struct {
	Keyword string `form:"keyword"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

// Normalize 去掉关键词首尾空白，并按页面约定收敛页码与每页条数。
func (q *ArticleListQuery) Normalize() {
	q.Keyword = strings.TrimSpace(q.Keyword)
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Limit < 1 {
		q.Limit = 20
	}
	if q.Limit > 100 {
		q.Limit = 100
	}
}

// ArticleIDQuery 是文章页面按 id 读取单条内容的查询串参数。
type ArticleIDQuery struct {
	ID        string `form:"id"`
	ProjectID string `form:"projectId"`
}

// Normalize 去掉 id 的首尾空白。
func (q *ArticleIDQuery) Normalize() {
	q.ID = strings.TrimSpace(q.ID)
	q.ProjectID = strings.TrimSpace(q.ProjectID)
}

// ArticleTranslationsQuery 是文章译文页的查询串参数。
type ArticleTranslationsQuery struct {
	Lang    string `form:"lang"`
	Project string `form:"project"`
	Keyword string `form:"keyword"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

// Normalize 去掉列表预置项的首尾空白，并按页面约定收敛页码与每页条数。
func (q *ArticleTranslationsQuery) Normalize() {
	q.Lang = strings.TrimSpace(q.Lang)
	q.Project = strings.TrimSpace(q.Project)
	q.Keyword = strings.TrimSpace(q.Keyword)
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Limit < 1 {
		q.Limit = 20
	}
	if q.Limit > 100 {
		q.Limit = 100
	}
}

type CreateReq struct {
	EntityType string         `json:"entityType" form:"entityType" binding:"required"`
	Slug       string         `json:"slug" form:"slug" binding:"required"`
	Data       map[string]any `json:"data" form:"data"`
}

type UpdateReq struct {
	ID   string         `json:"id" form:"id" binding:"required"`
	Data map[string]any `json:"data" form:"data"`
}

type GetReq struct {
	ID string `form:"id" binding:"required"`
}

type ListReq struct {
	EntityType string `form:"entityType"`
	Keyword    string `form:"keyword"`
	Limit      int    `form:"limit"`
	Offset     int    `form:"offset"`
}

// ListPageReq 是按页码读取内容列表的请求（Service 内完成总数统计与页码夹页）。
type ListPageReq struct {
	EntityType string
	Keyword    string
	Page       int
	Limit      int
}

type DeleteReq struct {
	ID string `form:"id" binding:"required"`
}
