package productdto

// BundleItemReq 是套装明细项请求。
type BundleItemReq struct {
	ItemProductID    string   `json:"itemProductId" form:"itemProductId"`
	Sort             int      `json:"sort" form:"sort"`
	MinQty           int      `json:"minQty" form:"minQty"`
	MaxQty           *int     `json:"maxQty" form:"maxQty"`
	DefaultQty       int      `json:"defaultQty" form:"defaultQty"`
	Optional         bool     `json:"optional" form:"optional"`
	AllowedVariantIDs []string `json:"allowedVariantIds" form:"allowedVariantIds"`
	DefaultVariantID string   `json:"defaultVariantId" form:"defaultVariantId"`
}

// SaveBundleReq 是套装明细整体保存请求。
type SaveBundleReq struct {
	ProjectID string          `json:"projectId" form:"projectId"`
	ProductID string          `json:"productId" form:"productId" binding:"required"`
	Items     []BundleItemReq `json:"items" form:"-"`
}

// BundleItemResp 是套装明细项的页面视图。
type BundleItemResp struct {
	ID               string
	ItemProductID    string
	ItemProductName  string
	ItemProductType  string
	Sort             int
	MinQty           int
	MaxQty           *int
	DefaultQty       int
	Optional         bool
	AllowedVariantIDs []string
	DefaultVariantID string
}
