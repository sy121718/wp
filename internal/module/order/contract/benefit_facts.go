package ordercontract

import (
	"context"
	orderdto "go_wp/internal/module/order/dto"
	"gorm.io/gorm"
)

type BenefitOrderFact = orderdto.BenefitOrderFact
type CustomerRewardCouponReq = orderdto.CustomerRewardCouponReq
type CustomerRewardCoupon = orderdto.CustomerRewardCoupon

// BenefitReader 保留按工程的有界只读订单事实查询，不推进消费状态。
type BenefitReader interface {
	ListBenefitFacts(context.Context, string, uint64, int) ([]BenefitOrderFact, error)
}
type BenefitRevision = orderdto.BenefitRevision

const BenefitLoyalty = "loyalty"
const BenefitAffiliate = "affiliate"

// BenefitConsumerPort 分别确认两个权益域已持久应用的版本，未确认或变更版本可重放。
type BenefitConsumerPort interface {
	LockBenefitFactsTx(context.Context, *gorm.DB, string, []uint64) ([]BenefitOrderFact, error)
	BenefitReader
	PendingBenefitFacts(context.Context, string, string, int) ([]BenefitOrderFact, error)
	ConfirmBenefitFacts(context.Context, string, string, []BenefitRevision) error
}
type RewardOrderPort interface {
	BenefitConsumerPort
	IssueCustomerRewardCouponTx(context.Context, *gorm.DB, *CustomerRewardCouponReq) (*CustomerRewardCoupon, error)
}
