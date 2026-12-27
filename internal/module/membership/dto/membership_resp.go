package membershipdto

import (
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

type EntitlementResp struct {
	Kind string `json:"kind"`

	ValueInt int64 `json:"valueInt"`
}

type TierResp struct {
	FreeShipping    bool   `json:"-"`
	HasDiscount     bool   `json:"-"`
	DiscountPercent int64  `json:"-"`
	HasEntitlement  bool   `json:"-"`
	CanDelete       bool   `json:"-"`
	ID              int64  `json:"id"`
	ProjectID       string `json:"projectId"`
	Name            string `json:"name"`

	SortOrder int `json:"sortOrder"`

	ThresholdAmount int64  `json:"thresholdAmount"`
	ThresholdOrders int64  `json:"thresholdOrders"`
	WindowDays      int    `json:"windowDays"`
	RuleMode        string `json:"ruleMode"`
	AutoUpgrade     bool   `json:"autoUpgrade"`
	ValidityDays    int    `json:"validityDays"`
	DowngradePolicy string `json:"downgradePolicy"`

	IsDefault bool   `json:"isDefault"`
	Remark    string `json:"remark"`

	Entitlements []EntitlementResp `json:"entitlements"`
	CreateTime   utils.JSONTime    `json:"createTime"`
	UpdateTime   utils.JSONTime    `json:"updateTime"`
}

type AssignmentResp struct {
	ID        int64  `json:"id"`
	ProjectID string `json:"projectId"`
	UserID    uint64 `json:"userId"`
	TierID    int64  `json:"tierId"`

	TierName string `json:"tierName"`

	Source string `json:"source"`

	AssignedAt utils.JSONTime  `json:"assignedAt"`
	ExpiresAt  *utils.JSONTime `json:"expiresAt"`
	UpdateTime utils.JSONTime  `json:"updateTime"`
}

// AssignmentPageResp 是会员归属分页结果：Total 与本页行出自同一事务，Page 已夹到有效范围。
type AssignmentPageResp struct {
	Pagination pagination.Page   `json:"-"`
	Items      []*AssignmentResp `json:"list"`
	Total      int64             `json:"total"`
	Page       int               `json:"page"`
	Size       int               `json:"size"`
}

type SaveEntitlementsResp struct {
	TierID int64 `json:"tierId"`

	Saved int `json:"saved"`
}

type RecalcResult struct {
	Scanned int `json:"scanned"`

	Changed int `json:"changed"`

	Skipped int `json:"skipped"`
}
