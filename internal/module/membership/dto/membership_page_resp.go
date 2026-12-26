package membershipdto

import (
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// MembershipTierRow 是会员等级列表的一行事实；文案与金额显示由模板取词 / 换算。
type MembershipTierRow struct {
	CanDelete bool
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
	ID     int64
	UserID uint64
	// CustomerName/CustomerEmail 由客户读口一次性批量取回；取不到时为空，
	// 模板回落到 userId（不隐藏行，避免把「查不到名字」误读成「没有归属」）。
	CustomerName  string
	CustomerEmail string
	TierID        int64
	TierName      string
	Source        string
	AssignedAt    utils.JSONTime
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

	LoadErr facing.Fact

	LoadFailed bool
}

// MembershipTierFormDrawerResp 是会员等级新建/编辑抽屉的渲染数据。
// Tier 为 nil 表示新建；非 nil 表示编辑该等级。
type MembershipTierFormDrawerResp struct {
	SelectedProject string
	Tier            *MembershipTierEdit
	IsEdit          bool
}

// MembershipAssignmentsPageResp 是会员归属整页的渲染数据。
type MembershipAssignmentsPageResp struct {
	Title           string
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	TierOptions     []TierOption
	SourceOptions   []ValueOption
	FilterTier      int64
	FilterTiers     []int64
	FilterSource    string
	FilterUser      uint64
	HasFilter       bool
	Rows            []MembershipAssignRow

	Page  int
	Total int64

	SourceManual string

	LoadErr    facing.Fact
	LoadFailed bool

	RecalcAvailable bool
	Pagination      pagination.Page
}

// ComputeHasFilter 判断会员归属列表当前是否启用了筛选条件。
func (r *MembershipAssignmentsPageResp) ComputeHasFilter() bool {
	if r == nil {
		return false
	}
	return len(r.FilterTiers) > 0 || r.FilterTier > 0 || r.FilterSource != "" || r.FilterUser > 0
}
