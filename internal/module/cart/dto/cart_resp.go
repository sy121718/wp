package cartdto

import paymentcontract "go_wp/internal/module/payment/contract"

// CartChangedResp 是购物车变化的访客片段数据：Receipt 决定回执文案。
type CartChangedResp struct {
	Receipt string
}

type CartItem struct {
	VariantID    string `json:"variantId"`
	ProductID    string `json:"productId"`
	ProductName  string `json:"productName"`
	VariantLabel string `json:"variantLabel"`
	SKU          string `json:"sku"`
	UnitPrice    int64  `json:"unitPrice"`
	Quantity     int    `json:"quantity"`
	LineTotal    int64  `json:"lineTotal"`

	Available   *int `json:"available"`
	Missing     bool `json:"missing"`
	MaxQuantity int  `json:"maxQuantity"`
}

type CartSnapshot struct {
	Items     []*CartItem `json:"items"`
	LineCount int         `json:"lineCount"`
	ItemCount int         `json:"itemCount"`
	Total     int64       `json:"total"`
	Currency  string      `json:"currency"`

	// RuleDiscount / FreeShipping / PayableTotal 是折扣规则试算结果（下单时以订单实际算价为准）。
	RuleDiscount int64 `json:"ruleDiscount"`
	FreeShipping bool  `json:"freeShipping"`
	PayableTotal int64 `json:"payableTotal"`
	Empty     bool        `json:"empty"`
	Cookie    string      `json:"-"`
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
