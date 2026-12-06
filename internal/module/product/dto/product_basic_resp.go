package productdto

// ProductBasic 是跨模块计算、下拉选择与前台轻量列表共用的商品基础投影。
// 只承载高频基础字段（名称、Slug、SKU、主图、价格、变体），不拉取描述/SEO/大 JSON。
type ProductBasic struct {
	ID                  string         `json:"id"`
	ProjectID           string         `json:"projectId"`
	Name                string         `json:"name"`
	Slug                string         `json:"slug"`
	SKUCode             string         `json:"skuCode"`
	Status              string         `json:"status"`
	DefaultImage        string         `json:"defaultImage"`
	DefaultPrice        *float64       `json:"defaultPrice"`
	DefaultComparePrice *float64       `json:"defaultComparePrice"`
	MinPrice            float64        `json:"minPrice"`
	ProductType         string         `json:"productType"`
	Variants            []VariantBasic `json:"variants,omitempty"`
}

// VariantBasic 是 ProductBasic 内附带的轻量变体基础投影。
type VariantBasic struct {
	ID           string   `json:"id"`
	ProductID    string   `json:"productId"`
	SKUCode      string   `json:"skuCode"`
	Price        float64  `json:"price"`
	ComparePrice *float64 `json:"comparePrice"`
	Image        string   `json:"image"`
	Enabled      bool     `json:"enabled"`
	Sort         int      `json:"sort"`
}
