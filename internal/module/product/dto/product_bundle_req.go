package productdto

// BundleItemReq 是套装明细项请求。
type BundleItemReq struct {
	ExtraPriceCents   int64    `json:"extraPriceCents"`
	ItemProductID     string   `json:"itemProductId" form:"itemProductId"`
	Sort              int      `json:"sort" form:"sort"`
	MinQty            int      `json:"minQty" form:"minQty"`
	MaxQty            *int     `json:"maxQty" form:"maxQty"`
	DefaultQty        int      `json:"defaultQty" form:"defaultQty"`
	Optional          bool     `json:"optional" form:"optional"`
	AllowedVariantIDs []string `json:"allowedVariantIds" form:"allowedVariantIds"`
	DefaultVariantID  string   `json:"defaultVariantId" form:"defaultVariantId"`
}

// SaveBundleReq 是套装明细整体保存请求。
type SaveBundleReq struct {
	PreserveVariantRules bool            `json:"-" form:"-"`
	ProjectID            string          `json:"projectId" form:"projectId"`
	ProductID            string          `json:"productId" form:"productId" binding:"required"`
	Items                []BundleItemReq `json:"items" form:"-"`
}

// BundleItemResp 是套装明细项的页面视图。
type BundleItemResp struct {
	ID                string
	ItemProductID     string
	ItemProductName   string
	ItemProductType   string
	Sort              int
	MinQty            int
	MaxQty            int
	HasMaxQty         bool
	DefaultQty        int
	Optional          bool
	AllowedVariantIDs []string
	DefaultVariantID  string
}

// BundleCandidateResp 是套装明细可选的商品项。
type BundleCandidateResp struct {
	ID   string
	Name string
	Type string
}

// SaveBundleFormReq 是套装明细表单（平行数组成对提交）。
type SaveBundleFormReq struct {
	ProjectID string `form:"projectId"`
	ProductID string `form:"productId" binding:"required"`
	// ItemProductIDAll 是全部候选行（与数量数组等长对齐）；ItemProductID 是其中勾选的行。
	ItemProductIDAll []string `form:"itemProductIdAll"`
	ItemProductID    []string `form:"itemProductId"`
	ItemMinQty       []string `form:"itemMinQty"`
	ItemMaxQty       []string `form:"itemMaxQty"`
	ItemDefaultQty   []string `form:"itemDefaultQty"`
}

// BundleConfigFormReq 是套装整体配置表单。
type BundleConfigFormReq struct {
	ProjectID   string `form:"projectId"`
	ProductID   string `form:"productId" binding:"required"`
	PricingMode string `form:"pricingMode"`
	DiscountPct string `form:"discountPct"`
	MinTotalQty string `form:"minTotalQty"`
	MaxTotalQty string `form:"maxTotalQty"`
	Layout      string `form:"layout"`
	ShowThumb   bool   `form:"showThumb,checkbox=1"`
	ShowQty     bool   `form:"showQty,checkbox=1"`
}
