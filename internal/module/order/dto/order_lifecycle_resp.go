package orderdto

import "time"

// LifecycleOrder 是本人复购/续费所需的原订单事实，不包含支付凭据和内部定价名单。
type LifecycleOrder struct {
	ID                                           uint64
	ProjectID, SiteID, OrderNo, Status, Currency string
	UserID                                       uint64
	Total                                        int64
	PaidAt                                       *time.Time
	CustomerEmail, CustomerName, CustomerPhone   string
	Shipping                                     OrderAddress
	Items                                        []LifecycleOrderItem
}
type LifecycleOrderItem struct {
	ID          uint64
	Name        string
	Purchase    OrderItemReq
	Reorderable bool
}

// LifecycleSourceItem为本人已付订单的可再次授权明细，不暴露他人的地址。
type LifecycleSourceItem struct {
	OrderID, ItemID                           uint64
	OrderNo, ProductName, VariantID, Currency string
	Quantity                                  int
	LineTotal                                 int64
}

// LifecycleStatus为跨域持久转化投影提供批量付款/退款事实。
type LifecycleStatus struct {
	SiteID          string
	ID              uint64
	Status          string
	Total, Refunded int64
	PaidAt          *time.Time
}
