package membershipdto

import "time"

type ListTiersReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
}

// TiersPageQuery 是会员等级页的查询串。
type TiersPageQuery struct {
	Project string `form:"project"`
}

type TierEditQuery struct {
	Project string `form:"project"`
	Edit    int64  `form:"edit" binding:"required,gt=0" validate:"required,gt=0"`
}

type GetTierReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	TierID    int64  `json:"tierId" form:"tierId"`
}

type EntitlementReq struct {
	Kind string `json:"kind" form:"kind"`

	ValueInt int64 `json:"valueInt" form:"valueInt"`
}

type CreateTierReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	Name      string `json:"name" form:"name"`

	SortOrder int `json:"sortOrder" form:"sortOrder"`

	ThresholdAmount int64  `json:"thresholdAmount" form:"thresholdAmount"`
	ThresholdOrders int64  `json:"thresholdOrders" form:"thresholdOrders"`
	WindowDays      int    `json:"windowDays" form:"windowDays"`
	RuleMode        string `json:"ruleMode" form:"ruleMode"`
	AutoUpgrade     bool   `json:"autoUpgrade" form:"autoUpgrade"`
	ValidityDays    int    `json:"validityDays" form:"validityDays"`
	DowngradePolicy string `json:"downgradePolicy" form:"downgradePolicy"`

	IsDefault bool   `json:"isDefault" form:"isDefault"`
	Remark    string `json:"remark" form:"remark"`

	Entitlements []EntitlementReq `json:"entitlements" form:"entitlements"`
}

type UpdateTierReq struct {
	ProjectID string  `json:"projectId" form:"projectId"`
	TierID    int64   `json:"tierId" form:"tierId"`
	Name      *string `json:"name" form:"name"`
	SortOrder *int    `json:"sortOrder" form:"sortOrder"`

	ThresholdAmount *int64  `json:"thresholdAmount" form:"thresholdAmount"`
	ThresholdOrders *int64  `json:"thresholdOrders" form:"thresholdOrders"`
	WindowDays      *int    `json:"windowDays" form:"windowDays"`
	RuleMode        *string `json:"ruleMode" form:"ruleMode"`
	AutoUpgrade     *bool   `json:"autoUpgrade" form:"autoUpgrade"`
	ValidityDays    *int    `json:"validityDays" form:"validityDays"`
	DowngradePolicy *string `json:"downgradePolicy" form:"downgradePolicy"`
	IsDefault       *bool   `json:"isDefault" form:"isDefault"`
	Remark          *string `json:"remark" form:"remark"`

	// Entitlements 是权益整表：nil = 本次不动权益；非 nil（含空切片）= 按提交值整表替换。
	// 等级编辑抽屉把基本信息与权益放在同一张表单里，因此两者必须同一个事务落库。
	Entitlements []EntitlementReq `json:"entitlements" form:"entitlements"`
}

type DeleteTierReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	TierID    int64  `json:"tierId" form:"tierId"`
}

type SaveEntitlementsReq struct {
	ProjectID string           `json:"projectId" form:"projectId"`
	TierID    int64            `json:"tierId" form:"tierId"`
	Items     []EntitlementReq `json:"items" form:"items"`
}

type ResolveReq struct {
	ProjectID string `json:"projectId" form:"projectId"`

	UserID uint64 `json:"userId" form:"userId"`
}

type ListAssignmentsReq struct {
	ProjectID string `json:"projectId" form:"projectId"`

	TierID  int64   `json:"tierId" form:"-"`
	TierIDs []int64 `json:"tierIds" form:"tierId"`

	Source string `json:"source" form:"source"`

	UserID uint64 `json:"userId" form:"userId"`
	Page   int    `json:"page" form:"page"`
	Size   int    `json:"size" form:"size"`
}

type AssignManualReq struct {
	ExpiresAt *time.Time `json:"expiresAt" form:"-"`
	ProjectID string     `json:"projectId" form:"projectId"`
	UserID    uint64     `json:"userId" form:"userId"`
	TierID    int64      `json:"tierId" form:"tierId"`
}

type UnlockManualReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	UserID    uint64 `json:"userId" form:"userId"`
}

type RecalcProjectReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
}

// 页面表单：普通控件提交，服务端负责把「门槛元」与「权益勾选」映射成业务对象。
// 复杂结构（EntitlementReq 清单）不从这里走 —— 表单只有真实控件能表达的字段。

type TierFormReq struct {
	ProjectID       string  `form:"projectId"`
	TierID          string  `form:"tierId"`
	Name            string  `form:"name"`
	ThresholdYuan   string  `form:"thresholdYuan"`
	ThresholdOrders int64   `form:"thresholdOrders"`
	WindowDays      int     `form:"windowDays"`
	RuleMode        string  `form:"ruleMode"`
	AutoUpgrade     string  `form:"autoUpgrade"`
	ValidityDays    int     `form:"validityDays"`
	DowngradePolicy string  `form:"downgradePolicy"`
	SortOrder       string  `form:"sortOrder"`
	IsDefault       string  `form:"isDefault"`
	Remark          *string `form:"remark"`

	FreeShipping    string `form:"freeShipping"`
	DiscountPercent string `form:"discountPercent"`
}

type EntitlementFormReq struct {
	ProjectID       string `form:"projectId"`
	TierID          string `form:"tierId"`
	FreeShipping    string `form:"freeShipping"`
	DiscountPercent string `form:"discountPercent"`
}

type AssignFormReq struct {
	ExpiresAt string `form:"expiresAt"`
	ProjectID string `form:"projectId"`
	UserID    string `form:"userId"`
	TierID    string `form:"tierId"`
}

type UnlockFormReq struct {
	ProjectID string `form:"projectId"`
	UserID    string `form:"userId"`
}

type DeleteTierFormReq struct {
	ProjectID string `form:"projectId"`
	TierID    string `form:"tierId"`
}
