package orderdto

// OrderVariantLookupQuery 绑定异步选品器查询参数。
type OrderVariantLookupQuery struct {
	Project string `form:"project" binding:"required,uuid"`
	SiteID  string `form:"siteId" binding:"omitempty,uuid"`
	Keyword string `form:"q" binding:"max=100"`
	Limit   int    `form:"limit" binding:"omitempty,min=1,max=50"`
}

// OrderVariantSKULineResp 是选品器返回的套餐/多 SKU 组件构成项。
type OrderVariantSKULineResp struct {
	SKUCode string `json:"skuCode"`
	Qty     int    `json:"qty"`
}

// OrderVariantLookupItem 是异步选品器的单条商品变体结果。
type OrderVariantLookupItem struct {
	ProductID    string                    `json:"productId"`
	VariantID    string                    `json:"variantId"`
	ProductName  string                    `json:"productName"`
	VariantLabel string                    `json:"variantLabel"`
	SKU          string                    `json:"sku"`
	Price        int64                     `json:"price"`
	PriceText    string                    `json:"priceText"`
	IsBundle     bool                      `json:"isBundle"`
	Available    int                       `json:"available"`
	HasAvailable bool                      `json:"hasAvailable"`
	SKULines     []OrderVariantSKULineResp `json:"skuLines"`
}
