package cartdto

import "time"

// CheckoutQuoteResp 只含访客可见的独立金额事实；不暴露自动优惠码、规则依据、SKU构成或支付凭证。
type CheckoutQuoteResp struct {
	ShippingProgress   *ShippingProgress `json:"shippingProgress,omitempty"`
	TaxTotal           int64             `json:"taxTotal"`
	TaxAddedTotal      int64             `json:"taxAddedTotal"`
	NetSubtotal        int64             `json:"netSubtotal"`
	PricesIncludeTax   bool              `json:"pricesIncludeTax"`
	Currency           string            `json:"currency"`
	Subtotal           int64             `json:"subtotal"`
	CouponDiscount     int64             `json:"couponDiscount"`
	CouponName         string            `json:"couponName"`
	EligibleSubtotal   int64             `json:"eligibleSubtotal"`
	MembershipDiscount int64             `json:"membershipDiscount"`
	RulesDiscount      int64             `json:"rulesDiscount"`
	ShippingTotal      int64             `json:"shippingTotal"`
	Total              int64             `json:"total"`
	QuoteToken         string            `json:"quoteToken"`
	ExpiresUnix        int64             `json:"expiresUnix"`
	ExpiresAt          time.Time         `json:"expiresAt"`
}
