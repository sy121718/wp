package cartdto

import (
	paymentcontract "go_wp/internal/module/payment/contract"
	productcontract "go_wp/internal/module/product/contract"
)

// CartChangedResp 是购物车变化的访客片段数据：Receipt 决定回执文案。
type CartQuoteResp struct {
	*productcontract.PurchaseLineQuote
	Currency string
}

type CartChangedResp struct {
	Receipt string
}

type CartItem struct {
	LineID          string                                 `json:"lineId"`
	Selections      []productcontract.PurchaseSelectionReq `json:"selections,omitempty"`
	Purchase        productcontract.PurchaseSnapshot       `json:"purchase"`
	MinimumQuantity int                                    `json:"minimumQuantity"`
	VariantID       string                                 `json:"variantId"`
	ProductID       string                                 `json:"productId"`
	ProductName     string                                 `json:"productName"`
	VariantLabel    string                                 `json:"variantLabel"`
	SKU             string                                 `json:"sku"`
	UnitPrice       int64                                  `json:"unitPrice"`
	Quantity        int                                    `json:"quantity"`
	LineTotal       int64                                  `json:"lineTotal"`

	HasAvailabilityBound bool   `json:"hasAvailabilityBound"`
	AvailabilityBound    int    `json:"availabilityBound"`
	AvailabilityKnown    bool   `json:"availabilityKnown"`
	Available            *int   `json:"available"`
	State                string `json:"state"`
	PriceValid           bool   `json:"priceValid"`
	CanChangeQuantity    bool   `json:"canChangeQuantity"`
	CanDelete            bool   `json:"canDelete"`
	MaxQuantity          int    `json:"maxQuantity"`
}

// ShippingProgress 用与正式结算相同的整数分表示商品净额、免邮门槛与差额。
type ShippingProgress struct {
	Net       int64 `json:"net"`
	Threshold int64 `json:"threshold"`
	Remaining int64 `json:"remaining"`
	Eligible  bool  `json:"eligible"`
}

type CartSnapshot struct {
	ShippingProgress   *ShippingProgress              `json:"shippingProgress,omitempty"`
	CouponName         string                         `json:"couponName"`
	AutomaticCoupon    bool                           `json:"automaticCoupon"`
	CouponDiscount     int64                          `json:"couponDiscount"`
	MembershipDiscount int64                          `json:"membershipDiscount"`
	CanCheckout        bool                           `json:"canCheckout"`
	ProjectID          string                         `json:"-"`
	PricedLines        *productcontract.PurchaseQuote `json:"-"`
	Items              []*CartItem                    `json:"items"`
	LineCount          int                            `json:"lineCount"`
	ItemCount          int                            `json:"itemCount"`
	Total              int64                          `json:"total"`
	Currency           string                         `json:"currency"`

	// RuleDiscount / FreeShipping / PayableTotal 是折扣规则试算结果（下单时以订单实际算价为准）。
	RuleDiscount int64  `json:"ruleDiscount"`
	FreeShipping bool   `json:"freeShipping"`
	PayableTotal int64  `json:"payableTotal"`
	Empty        bool   `json:"empty"`
	Cookie       string `json:"-"`
}

type CheckoutResp struct {
	Action   *paymentcontract.PaymentAction `json:"action,omitempty"`
	OrderID  uint64                         `json:"orderId"`
	OrderNo  string                         `json:"orderNo"`
	Status   string                         `json:"status"`
	Total    int64                          `json:"total"`
	Currency string                         `json:"currency"`
	Paid     bool                           `json:"paid"`

	PaymentError  string `json:"paymentError,omitempty"`
	Email         string `json:"email"`
	AccountMailed bool   `json:"accountMailed"`
	Cookie        string `json:"-"`
}
