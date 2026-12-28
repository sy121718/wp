package orderdto

import productcontract "go_wp/internal/module/product/contract"

// CartPricingReq 只供可信购物车服务消费同一次商品报价，不是HTTP金额输入。
type CartPricingReq struct {
	ShippingProgress bool
	ProjectID        string
	SiteID           string
	UserID           *uint64
	Items            []OrderItemReq
	PurchaseQuote    *productcontract.PurchaseQuote
}
