package contentdto

import (
	"time"

	"go_wp/pkg/pagination"
)

type ArticleHistoryQuery struct {
	ProjectID string `query:"projectId,trim" binding:"required,uuid"`
	ID        string `query:"id,trim" binding:"required,uuid"`
	Page      int    `query:"page" binding:"min=0"`
}

type ArticleHistoryResp struct {
	ProjectID, ID string
	Total         int64
	Revision      int64
	UpdatedAt     time.Time
	Rows          []ArticleChangeResp
	Pagination    pagination.Page
}

type ArticleChangeResp struct {
	Kind          string
	OperatorID    int64
	OperatorName  string
	OperatorEdits int64
	CreatedAt     time.Time
	Fields        []ArticleFieldChange
}

type ArticleFieldChange struct {
	Field       string `json:"field"`
	Before      string `json:"before"`
	After       string `json:"after"`
	OldFragment string `json:"-"`
	NewFragment string `json:"-"`
}
