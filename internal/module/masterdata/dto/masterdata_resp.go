package masterdatadto

import (
	"time"

	masterdataenums "go_wp/internal/module/masterdata/enums"
	"go_wp/pkg/pagination"
)

type ChangeResp struct {
	// 片段在模板中按当前语言取词和格式化时间，JSON 接口仍返回原始字段。
	OccurredAt  time.Time                 `json:"-"`
	ActionLabel masterdataenums.LabelPair `json:"-"`
	FieldLabel  masterdataenums.LabelPair `json:"-"`

	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	EntityType  string `json:"entityType"`
	EntityID    string `json:"entityId"`
	EntityLabel string `json:"entityLabel"`
	Action      string `json:"action"`
	Field       string `json:"field"`
	OldValue    string `json:"oldValue"`
	NewValue    string `json:"newValue"`
	Origin      string `json:"origin"`
	OperatorID  string `json:"operatorId"`
	CreatedAt   string `json:"createdAt"`
}

type EntityHistoryResp struct {
	EntityType     string `json:"entityType"`
	EntityID       string `json:"entityId"`
	EntityLabel    string `json:"entityLabel"`
	ChangeCount    int64  `json:"changeCount"`
	LastAction     string `json:"lastAction"`
	LastField      string `json:"lastField"`
	LastOperatorID string `json:"lastOperatorId"`
	LastAt         string `json:"lastAt"`
}

type EntityTimelineResp struct {
	Pagination  pagination.Page `json:"-"`
	EntityType  string          `json:"entityType"`
	EntityID    string          `json:"entityId"`
	EntityLabel string          `json:"entityLabel"`
	Total       int64           `json:"total"`
	Page        int             `json:"page"`
	Limit       int             `json:"limit"`
	Changes     []*ChangeResp   `json:"changes"`
}

type ChangePageResp struct {
	Pagination pagination.Page `json:"-"`
	List       []*ChangeResp   `json:"list"`
	Total      int64           `json:"total"`
	Page       int             `json:"page"`
	Limit      int             `json:"limit"`
}

type EntityHistoryPageResp struct {
	Pagination pagination.Page      `json:"-"`
	List       []*EntityHistoryResp `json:"list"`
	Total      int64                `json:"total"`
	Page       int                  `json:"page"`
	Limit      int                  `json:"limit"`
}
