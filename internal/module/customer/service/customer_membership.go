package customerservice

import (
	"context"

	customerenums "go_wp/internal/module/customer/enums"
	membershipcontract "go_wp/internal/module/membership/contract"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	"go_wp/pkg/utils/sitetz"
)

// CustomerMembershipEditor 组合客户与会员事实，客户账号必须真实存在。
type CustomerMembershipEditor struct {
	Customers  usercontract.CustomerAdminPort
	Tiers      membershipcontract.TierAdminPort
	Membership membershipcontract.PreviewReader
}

type CustomerMembershipEditResult struct {
	Customer   *usercontract.CustomerResp
	ProjectID  string
	Tiers      []*membershipcontract.TierResp
	Membership *membershipcontract.Membership
	Timezone   string
}

func (s *CustomerMembershipEditor) Load(ctx context.Context, projectID string, userID uint64) (*CustomerMembershipEditResult, error) {
	if s.Customers == nil || s.Tiers == nil || s.Membership == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerCapabilityMissing)
	}
	if projectID == "" || userID == 0 {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	customer, err := s.Customers.GetCustomer(ctx, userID)
	if err != nil {
		return nil, err
	}
	if customer == nil {
		return nil, userenums.Err(userenums.ErrUserNotFound)
	}
	tiers, err := s.Tiers.ListTiers(ctx, &membershipcontract.ListTiersReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	member, err := s.Membership.PreviewMembership(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}
	if member == nil {
		return nil, customerenums.Err(customerenums.KeyCustomerCapabilityMissing)
	}
	return &CustomerMembershipEditResult{Customer: customer, ProjectID: projectID, Tiers: tiers, Membership: member, Timezone: sitetz.Name()}, nil
}
