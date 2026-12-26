package maildto

import "go_wp/pkg/pagination"

type CampaignItem struct {
	CanPlan           bool   `json:"-"`
	CanCancelSchedule bool   `json:"-"`
	CanDelete         bool   `json:"-"`
	ID                uint64 `json:"id"`
	Name              string `json:"name"`
	Status            string `json:"status"`
	AccountID         uint64 `json:"accountId"`
	TemplateID        uint64 `json:"templateId"`
	SegmentID         uint64 `json:"segmentId"`
	// SegmentName 是目标分群名（0 号分群为空，表示「全部已订阅」）；页面直接显示名字。
	SegmentName string `json:"segmentName,omitempty"`
	Subject     string `json:"subject"`
	TotalCount  int    `json:"totalCount"`
	SentCount   int    `json:"sentCount"`
	FailedCount int    `json:"failedCount"`
	StartedAt   string `json:"startedAt"`
	FinishedAt  string `json:"finishedAt"`
	CreateTime  string `json:"createTime"`
}

type CampaignListResp struct {
	HasDeletable bool            `json:"-"`
	Statuses     []string        `json:"-"`
	Pagination   pagination.Page `json:"-"`
	Items        []CampaignItem  `json:"items"`
	Total        int64           `json:"total"`
	Page         int             `json:"page"`
	PageSize     int             `json:"pageSize"`
}

type StartCampaignResp struct {
	CampaignID uint64 `json:"campaignId"`
	Total      int64  `json:"total"`
	Queued     bool   `json:"queued"`
}
