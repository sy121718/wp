package membershipdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// MembershipTierRow 是会员等级列表的一行事实；文案与金额显示由模板取词 / 换算。
type MembershipTierRow struct {
	ID        int64
	Name      string
	SortOrder int

	ThresholdAmount int64
	IsDefault       bool
	Remark          string

	FreeShipping bool

	HasDiscount     bool
	DiscountPercent int64

	HasEntitlement bool
}

// MembershipTierEdit 是等级编辑区的回填事实：门槛保持分，折扣保持原始数值。
type MembershipTierEdit struct {
	ID              int64
	Name            string
	SortOrder       int
	ThresholdAmount int64
	Remark          string
	FreeShipping    bool
	HasDiscount     bool
	DiscountPercent int64
	IsDefault       bool
}

// MembershipAssignRow 是会员归属列表的一行事实。
type MembershipAssignRow struct {
	ID         int64
	UserID     uint64
	TierID     int64
	TierName   string
	Source     string
	AssignedAt utils.JSONTime
}

// MembershipTiersPageResp 是会员等级与权益整页的渲染数据。
type MembershipTiersPageResp struct {
	Title           string
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Tiers           []MembershipTierRow

	HasTiers bool

	KindFreeShippingValue string
	KindDiscountValue     string

	ListQuery string

	LoadErr string

	LoadFailed bool
}

// MembershipTierEditPageResp 是会员等级编辑独立页的渲染数据。
type MembershipTierEditPageResp struct {
	Title                 string `view:"title"`
	SelectedProject       string
	Tier                  *MembershipTierEdit
	KindFreeShippingValue string
	KindDiscountValue     string
	ListHref              string
	LoadErr               string
}

// MembershipTierFormPageResp 是会员等级新建页的渲染数据。
type MembershipTierFormPageResp struct {
	Title                 string `view:"title"`
	SelectedProject       string
	KindFreeShippingValue string
	KindDiscountValue     string
	CancelHref            string
}

// MembershipAssignmentsPageResp 是会员归属整页的渲染数据。
type MembershipAssignmentsPageResp struct {
	Title           string
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	TierOptions     []TierOption
	SourceOptions   []ValueOption
	FilterTier      int64
	FilterSource    string
	FilterUser      uint64
	Rows            []MembershipAssignRow

	Page  int
	Total int64

	SourceManual string

	ListQuery string

	LoadErr    string
	LoadFailed bool

	RecalcAvailable bool
	Pagination      pagination.Page
}
