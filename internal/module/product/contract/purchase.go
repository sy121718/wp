package productcontract

import (
	"context"
	productdto "go_wp/internal/module/product/dto"
	"gorm.io/gorm"
)

type PurchaseSelectionReq = productdto.PurchaseSelectionReq
type PurchaseLineReq = productdto.PurchaseLineReq
type PurchaseSnapshot = productdto.PurchaseSnapshotResp

type PurchaseScope struct {
	ProjectID           string
	SiteID              string
	PublishedOnly       bool
	AllowUnavailable    bool // 仅供读取，结算不允许跳过失效行。
	CompareIndividually bool // 单独按各自起订量比较，同行之间不竞争库存。
}

type PurchaseProductPort interface {
	VariantSnapshotPort
	PurchaseQuotePort
}

type PurchaseLineQuote struct {
	ActivePath        string
	State             string
	PriceValid        bool
	CanChangeQuantity bool
	AvailabilityKnown bool
	LineID            string
	Quantity          int
	UnitPrice         int64
	Available         *int
	LineTotal         int64
	Variant           *VariantSnapshot
	Snapshot          PurchaseSnapshot
}

type PurchaseQuote struct {
	Lines    []*PurchaseLineQuote
	Subtotal int64
}

type PurchaseQuotePort interface {
	QuotePurchaseLines(context.Context, PurchaseScope, []PurchaseLineReq) (*PurchaseQuote, error)
	QuotePurchaseLinesTx(context.Context, *gorm.DB, PurchaseScope, []PurchaseLineReq) (*PurchaseQuote, error)
}
