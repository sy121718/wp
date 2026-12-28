package orderdto

import "time"

// BenefitOrderFact 是订单本域事务冻结的权益依据，认证用户与按邮箱关联的客户明确分开。
type BenefitOrderFact struct {
	ConsumerMask        int64
	OrderID             uint64
	ProjectID           string
	SourceSiteID        string
	AuthenticatedUserID uint64
	ActorHash           string
	AcquisitionID       string
	OrderNo             string
	Status              string
	Currency            string
	Basis               int64
	Total               int64
	Refunded            int64
	PaidAt              *time.Time
	Revision            int64
	CreateTime          time.Time
	UpdateTime          time.Time
}

// BenefitRevision 是消费域已经持久应用的精确订单事实版本。
type BenefitRevision struct {
	OrderID  uint64
	Revision int64
}
