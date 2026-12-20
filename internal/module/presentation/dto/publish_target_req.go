package presentationdto

import (
	"time"

	json "go_wp/pkg/jsonx"
)

// SetPublishTargetReq 设置实体向某站点的投放关系。
type SetPublishTargetReq struct {
	ProjectID   string          `json:"projectId" binding:"required"`
	SiteID      string          `json:"siteId" binding:"required"`
	EntityType  string          `json:"entityType" binding:"required"`
	EntityID    string          `json:"entityId" binding:"required"`
	Enabled     bool            `json:"enabled"`
	SEOOverride json.RawMessage `json:"seoOverride"`
}

// ReplacePublishTargetsReq 批量替换某实体的目标投放站点集合。
type ReplacePublishTargetsReq struct {
	ProjectID     string   `json:"projectId" binding:"required"`
	EntityType    string   `json:"entityType" binding:"required"`
	EntityID      string   `json:"entityId" binding:"required"`
	TargetSiteIDs []string `json:"targetSiteIds"`
}

// ListPublishTargetsReq 查询实体投放站点列表的入参。
type ListPublishTargetsReq struct {
	ProjectID  string `form:"projectId" binding:"required"`
	EntityType string `form:"entityType" binding:"required"`
	EntityID   string `form:"entityId" binding:"required"`
}

// PublishTargetResp 表示实体向某站点的投放事实与版本。
type PublishTargetResp struct {
	ProjectID   string          `json:"projectId"`
	SiteID      string          `json:"siteId"`
	EntityType  string          `json:"entityType"`
	EntityID    string          `json:"entityId"`
	Enabled     bool            `json:"enabled"`
	Revision    int64           `json:"revision"`
	SEOOverride json.RawMessage `json:"seoOverride"`
	CreatedAt   time.Time       `json:"createTime"`
	UpdatedAt   time.Time       `json:"updateTime"`
}

// ReplacePublishTargetsResp 返回批量替换后的目标集合与本次停用站点。
type ReplacePublishTargetsResp struct {
	TargetSiteIDs   []string `json:"targetSiteIds"`
	DisabledSiteIDs []string `json:"disabledSiteIds"`
}

// TargetWithdrawReceipt 记录随撤回事务一同持久化的站点待清理回执。
type TargetWithdrawReceipt struct {
	ProjectID  string
	SiteID     string
	EntityType string
	EntityID   string
	Revision   int64
	ReceiptID  string
	Paths      []string
}
