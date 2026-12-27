package productdto

// PurchaseTierFact 是服务端计算好的档位价格，模板只负责显示。
type PurchaseTierFact struct {
	PercentOff      int   `json:"percentOff"`
	MinimumQuantity int   `json:"minimumQuantity"`
	UnitPrice       int64 `json:"unitPrice"`
}

type PurchaseRuleFact struct {
	VariantName     string             `json:"variantName"`
	ID              string             `json:"id"`
	VariantID       string             `json:"variantId"`
	MinimumQuantity int                `json:"minimumQuantity"`
	Kind            string             `json:"kind"`
	Tiers           []PurchaseTierFact `json:"tiers"`
	PercentTiers    []int              `json:"percentTiers,omitempty"`
}

type PurchaseSelectionFact struct {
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

// PurchaseSnapshot 在订单行冻结本次实际价格、规则依据与每套选择，售后不回读新配置。
type PurchaseSnapshot struct {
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
	Selections            []PurchaseSelectionFact `json:"selections,omitempty"`
}

type PurchaseChoiceFact struct {
	Allowed   bool
	VariantID string
	Label     string
	Price     int64
	Default   bool
}

type PurchaseItemFact struct {
	ID              string
	ProductID       string
	Name            string
	MinimumQuantity int
	MaximumQuantity int
	DefaultQuantity int
	ExtraPrice      int64
	Choices         []PurchaseChoiceFact
}

type PurchaseOptionsResp struct {
	Currency             string
	ProjectID            string
	ProductID            string
	VariantID            string
	MinimumQuantity      int
	Rules                []PurchaseRuleFact
	Items                []PurchaseItemFact
	MinimumTotalQuantity int
	MaximumTotalQuantity int
	PricingMode          string
	DiscountPercent      int
}
