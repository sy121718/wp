package orderdto

import json "go_wp/pkg/jsonx"

// CheckoutQuote 只在可信服务之间传递；HTTP 绑定不能注入报价或运费依据。
type CheckoutQuote struct {
	TaxTotal           int64
	TaxAddedTotal      int64
	NetSubtotal        int64
	PricesIncludeTax   bool
	TaxSnapshot        json.RawMessage
	CouponCode         string
	CouponName         string
	AutomaticCoupon    bool
	EligibleSubtotal   int64
	ExistingOrderID    uint64
	UserID             *uint64
	Lines              []CheckoutLineBasis
	Currency           string
	FXRate             string
	Subtotal           int64
	CouponDiscount     int64
	MembershipDiscount int64
	RulesDiscount      int64
	ShippingTotal      int64
	Total              int64
	ShippingBase       int64
	ShippingThreshold  int64
	MemberTierID       int64
	MemberPercent      int64
	MemberFreeShipping bool
	CouponBasis        json.RawMessage
	RuleBasis          json.RawMessage
}
type CheckoutLineBasis struct {
	LineID           string
	ProductID        string
	VariantID        string
	Quantity         int
	UnitPrice        int64
	SKULines         json.RawMessage
	PurchaseSnapshot json.RawMessage
}
