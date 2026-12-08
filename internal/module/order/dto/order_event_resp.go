package orderdto

import "time"

// OrderPaidEvent 是订单支付成功后的对外 webhook 载荷。
// 它是输出 JSON 对象，定义在 dto 而不是 service；service 只构造并派发。
type OrderPaidEvent struct {
	OrderID uint64 `json:"orderId"`

	OrderNo string `json:"orderNo"`

	Status string `json:"status"`

	Currency string `json:"currency"`

	Total int64 `json:"total"`

	Subtotal      int64 `json:"subtotal"`
	DiscountTotal int64 `json:"discountTotal"`
	ShippingTotal int64 `json:"shippingTotal"`
	TaxTotal      int64 `json:"taxTotal"`

	PaymentMethod string `json:"paymentMethod"`

	TransactionID string `json:"transactionId"`

	PaidAt time.Time `json:"paidAt"`
}
