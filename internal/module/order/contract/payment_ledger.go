package ordercontract

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// PaymentSettlement 是支付模块向订单提供的已验真落账事实。
type PaymentSettlement struct {
	ProjectID, OrderNo, ChannelCode, ChannelTitle, ProviderTradeNo, Currency string
	OrderID                                                                  uint64
	AmountMinor, FeeAmountMinor                                              int64
	PaidAt                                                                   time.Time
}

// PaymentSettlementResult 记录提交后需要分发的订单状态。
type PaymentSettlementResult struct {
	ProjectID                                               string
	OrderID                                                 uint64
	OrderNo, Status, Currency, TransactionID, PaymentMethod string
	Total, Subtotal, DiscountTotal, ShippingTotal, TaxTotal int64
	PaidAt                                                  time.Time
	AlreadySettled, NeedsManualReview                       bool
}

// PaymentLedger 供支付模块在同一工程事务内落账和记费。
type PaymentLedger interface {
	PaymentOrderAtSite(ctx context.Context, projectID, siteID string, orderID uint64) (bool, error)
	ApplyPaymentTx(context.Context, *gorm.DB, *PaymentSettlement) (*PaymentSettlementResult, error)
	DispatchOrderPaid(context.Context, *PaymentSettlementResult)
	ReserveRefundTx(context.Context, *gorm.DB, *RefundRequest) error
	ApplyRefundTx(context.Context, *gorm.DB, *RefundRequest, *RefundResult) (bool, error)
	DispatchOrderRefunded(context.Context, string, uint64)
}
