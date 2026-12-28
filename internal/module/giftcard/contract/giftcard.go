package giftcardcontract

import (
	"context"
	"gorm.io/gorm"
)

// MethodPrefix 为站内余额支付保留，外部通道不得使用。
const MethodPrefix = "gc:"

type Choice struct{ ID, Name string }
type Reader interface {
	Choices(ctx context.Context, project, site string, user uint64, currency string, total int64) ([]Choice, error)
}

type Settlement struct {
	ProjectID, SiteID, CardID, Currency, OrderNo string
	UserID, OrderID                              uint64
	Total, Refunded                              int64
}
type Ledger interface {
	Reader
	ChargeTx(ctx context.Context, tx *gorm.DB, in Settlement) (transactionID, name string, err error)
	RefundTx(ctx context.Context, tx *gorm.DB, in Settlement) error
}
