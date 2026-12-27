package membershipdto

import (
	projectcontract "go_wp/internal/module/project/contract"
)

// MembershipTiersPageResp 是会员等级与权益整页的渲染数据。
type MembershipTiersPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Tiers           []*TierResp

	HasTiers bool
}

// MembershipTierFormDrawerResp 是会员等级新建/编辑抽屉的渲染数据。
// Tier 为 nil 表示新建；非 nil 表示编辑该等级。
type MembershipTierFormDrawerResp struct {
	SelectedProject string
	Tier            *TierResp
	IsEdit          bool
}
