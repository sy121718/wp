package productdto

// PurchaseSelectionReq 只接受已配置条目、选中变体和每套件数，不接收客户端价格或库存构成。
type PurchaseSelectionReq struct {
	ItemID    string `json:"itemId"`
	VariantID string `json:"variantId"`
	Quantity  int    `json:"quantity"`
}

type PurchaseLineReq struct {
	LineID     string                 `json:"lineId" form:"lineId"`
	VariantID  string                 `json:"variantId" form:"variantId"`
	Quantity   int                    `json:"quantity" form:"quantity"`
	Selections []PurchaseSelectionReq `json:"selections,omitempty" form:"-"`
}

type PurchaseTierReq struct {
	MinimumQuantity int    `json:"minimumQuantity"`
	Price           string `json:"price"`
	PercentOff      int    `json:"percentOff"`
}

type PurchaseRuleSaveReq struct {
	ProjectID       string            `json:"projectId" form:"projectId"`
	ProductID       string            `json:"productId" form:"productId" binding:"required,uuid"`
	VariantID       string            `json:"variantId" form:"variantId"`
	MinimumQuantity int               `json:"minimumQuantity" form:"minimumQuantity"`
	Kind            string            `json:"kind" form:"kind"`
	Tiers           []PurchaseTierReq `json:"tiers" form:"-"`
	TierQuantities  []string          `json:"-" form:"tierQuantity"`
	TierPrices      []string          `json:"-" form:"tierPrice"`
	TierPercents    []string          `json:"-" form:"tierPercent"`
	Delete          bool              `json:"delete" form:"delete,checkbox=1"`
}

type PurchaseOptionsReq struct {
	ProjectID string `form:"-"`
	SiteID    string `form:"-"`
	ProductID string `form:"productId" binding:"required,uuid"`
	VariantID string `form:"variantId"`
}

type PurchaseRuleQueryReq struct {
	ProjectID string `form:"project"`
	ProductID string `form:"productId" binding:"required,uuid"`
}

type BundleItemRuleReq struct {
	ProjectID         string   `form:"projectId"`
	ProductID         string   `form:"productId" binding:"required,uuid"`
	ItemID            string   `form:"itemId" binding:"required,uuid"`
	MinimumQuantity   int      `form:"minimumQuantity"`
	MaximumQuantity   string   `form:"maximumQuantity"`
	DefaultQuantity   int      `form:"defaultQuantity"`
	ExtraPrice        string   `form:"extraPrice"`
	AllowedVariantIDs []string `form:"allowedVariantId"`
	DefaultVariantID  string   `form:"defaultVariantId"`
}

type PurchaseAdminOptionsReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	ProductID string `form:"productId" binding:"required,uuid"`
	VariantID string `form:"variantId"`
}
