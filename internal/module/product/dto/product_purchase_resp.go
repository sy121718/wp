package productdto

// PurchaseTierResp 是服务端计算好的档位价格，模板只负责显示。
type PurchaseTierResp struct {
	PercentOff      int   `json:"percentOff"`
	MinimumQuantity int   `json:"minimumQuantity"`
	UnitPrice       int64 `json:"unitPrice"`
}

type PurchaseRuleResp struct {
	VariantName     string             `json:"variantName"`
	ID              string             `json:"id"`
	VariantID       string             `json:"variantId"`
	MinimumQuantity int                `json:"minimumQuantity"`
	Kind            string             `json:"kind"`
	Tiers           []PurchaseTierResp `json:"tiers"`
	PercentTiers    []int              `json:"percentTiers,omitempty"`
}

type PurchaseSelectionResp struct {
	ItemID       string `json:"itemId"`
	ProductID    string `json:"productId"`
	VariantID    string `json:"variantId"`
	ProductName  string `json:"productName"`
	VariantLabel string `json:"variantLabel"`
	SKU          string `json:"sku"`
	Quantity     int    `json:"quantity"`
	UnitPrice    int64  `json:"unitPrice"`
	ExtraPrice   int64  `json:"extraPrice"`
}

// PurchaseSnapshotResp 在订单行冻结本次实际价格、规则依据与每套选择，售后不回读新配置。
type PurchaseSnapshotResp struct {
	CategoryIDs           []string                `json:"categoryIds,omitempty"`
	CompositionSource     string                  `json:"compositionSource,omitempty"`
	CompositionReason     string                  `json:"compositionReason,omitempty"`
	CompositionOperatorID uint64                  `json:"compositionOperatorId,omitempty"`
	OriginalSKULines      []SKULineReq            `json:"originalSkuLines,omitempty"`
	ManualSKULines        []SKULineReq            `json:"manualSkuLines,omitempty"`
	OverrideUnitPrice     *int64                  `json:"overrideUnitPrice,omitempty"`
	Version               int                     `json:"version"`
	BaseUnitPrice         int64                   `json:"baseUnitPrice"`
	UnitPrice             int64                   `json:"unitPrice"`
	RuleID                string                  `json:"ruleId,omitempty"`
	MinimumQuantity       int                     `json:"minimumQuantity"`
	TierMinimumQuantity   int                     `json:"tierMinimumQuantity,omitempty"`
	PricingMode           string                  `json:"pricingMode,omitempty"`
	DiscountPercent       int                     `json:"discountPercent,omitempty"`
	ExtraPrice            int64                   `json:"extraPrice"`
	Selections            []PurchaseSelectionResp `json:"selections,omitempty"`
}

type PurchaseChoiceResp struct {
	Allowed   bool
	VariantID string
	Label     string
	Price     int64
	Default   bool
}

type PurchaseItemResp struct {
	ID              string
	ProductID       string
	Name            string
	MinimumQuantity int
	MaximumQuantity int
	DefaultQuantity int
	ExtraPrice      int64
	Choices         []PurchaseChoiceResp
}

type PurchaseOptionsResp struct {
	Currency             string
	ProjectID            string
	ProductID            string
	VariantID            string
	MinimumQuantity      int
	Rules                []PurchaseRuleResp
	Items                []PurchaseItemResp
	MinimumTotalQuantity int
	MaximumTotalQuantity int
	PricingMode          string
	DiscountPercent      int
}
