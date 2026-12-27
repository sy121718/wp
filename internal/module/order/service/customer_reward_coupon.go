package orderservice

import (
	"context"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"gorm.io/gorm"
	"time"
)

// IssueCustomerRewardCouponTx 和积分扣减共享调用方事务。客户资格只用真实认证身份及本站投放。
func (s *Service) IssueCustomerRewardCouponTx(ctx context.Context, tx *gorm.DB, in *ordercontract.CustomerRewardCouponReq) (*ordercontract.CustomerRewardCoupon, error) {
	if in == nil || in.ProjectID == "" || in.SiteID == "" || in.AuthenticatedUserID == 0 || in.Amount <= 0 || !in.ExpiresAt.After(time.Now()) {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	row, err := s.CreateCouponTx(ctx, tx, &orderdto.CouponSaveReq{ProjectID: in.ProjectID, Code: in.Code, Name: "Points reward", DiscountType: "fixed", DiscountValue: in.Amount, MaxUses: 1, PerUserLimit: 1, Status: 1, EndsAt: in.ExpiresAt.UTC().Format("2006-01-02 15:04:05"), CouponEligibility: orderdto.CouponEligibility{AuthenticatedUserIDs: []uint64{in.AuthenticatedUserID}, SiteIDs: []string{in.SiteID}}})
	if err != nil {
		return nil, err
	}
	return &ordercontract.CustomerRewardCoupon{ID: row.ID, Code: row.Code, Amount: in.Amount, ExpiresAt: in.ExpiresAt.UTC().Truncate(time.Second)}, nil
}
