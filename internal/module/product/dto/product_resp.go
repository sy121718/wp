package productdto

import (
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

type ProductResp struct {
	Rating             *RatingResp     `json:"rating"`
	ID                 string          `json:"id"`
	ProjectID          string          `json:"projectId"`
	Name               string          `json:"name"`
	Subtitle           string          `json:"subtitle"`
	Description        json.RawMessage `json:"description"`
	DescriptionMode    string          `json:"-"`
	DescriptionBlockID string          `json:"-"`
	Slug               string          `json:"slug"`

	SKUCode       string `json:"skuCode"`
	Status        string `json:"status"`
	DraftRevision string `json:"draftRevision,omitempty"`

	PublishedAt    utils.JSONTime `json:"publishedAt"`
	Sort           int            `json:"sort"`
	Unit           string         `json:"unit"`
	Weight         *float64       `json:"weight"`
	SEOTitle       string         `json:"seoTitle"`
	SEODescription string         `json:"seoDescription"`
	Images         []string       `json:"images"`

	ImageAlts []string `json:"imageAlts"`

	AttributeIDs []string `json:"attributeIds"`
	CategoryIDs  []string `json:"categoryIds"`

	PrimaryCategoryID string          `json:"primaryCategoryId"`
	TagIDs            []string        `json:"tagIds"`
	RelatedIDs        []string        `json:"relatedIds"`
	BrandID           string          `json:"brandId"`
	ExtraBlockID      string          `json:"extraBlockId"`
	ProductType       string          `json:"productType"`
	SKUUnconfigured   bool            `json:"skuUnconfigured"`
	AvailableTotal    int             `json:"availableTotal"`
	CustomAttributes  json.RawMessage `json:"customAttributes"`
	BundleConfig      json.RawMessage `json:"bundleConfig"`

	// PageViews / Visitors 是最近 30 天该商品详情页的浏览量（PV）与独立访客数（UV）。
	PageViews int64 `json:"pageViews,omitempty"`
	Visitors  int64 `json:"visitors,omitempty"`

	DefaultPrice *float64        `json:"defaultPrice"`
	DefaultImage string          `json:"defaultImage"`
	Metadata     json.RawMessage `json:"metadata"`

	PriceMin float64 `json:"priceMin"`
	PriceMax float64 `json:"priceMax"`

	VariantCount int            `json:"variantCount"`
	Variants     []*VariantResp `json:"variants,omitempty"`

	Attributes []*AttributeResp `json:"attributes,omitempty"`

	Categories []*CategoryResp `json:"categories,omitempty"`

	Brand *BrandResp `json:"brand,omitempty"`

	Tags      []*TagResp     `json:"tags,omitempty"`
	CreatedAt utils.JSONTime `json:"createdAt"`
	UpdatedAt utils.JSONTime `json:"updatedAt"`

	StockState string `json:"stockState"`
	StockTotal int    `json:"stockTotal"`

	StockUnknown bool `json:"stockUnknown,omitempty"`

	StockWarehouses []*ProductWarehouseStockResp `json:"stockWarehouses,omitempty"`
}

type VisualDescriptionResp struct {
	ProjectID, ID, BlockID, SiteID string
}

type ProductWarehouseStockResp struct {
	WarehouseID   string `json:"warehouseId"`
	WarehouseCode string `json:"warehouseCode"`
	WarehouseName string `json:"warehouseName"`

	SKUCode string `json:"skuCode"`

	State string `json:"state"`

	TrackQuantity bool `json:"trackQuantity"`
	Quantity      int  `json:"quantity"`

	CostPrice *float64 `json:"costPrice"`
}

// VariantStockBindingResp 描述库存管理方式及单 SKU 绑定初值。组合构成保留在 SKULines。
type VariantStockBindingResp struct {
	Managed   bool
	Composite bool
	VariantSKULineResp
}

type VariantResp struct {
	StockBinding       VariantStockBindingResp `json:"-"`
	NextEnabled        string                  `json:"-"`
	ID                 string                  `json:"id"`
	ProductID          string                  `json:"productId"`
	SKUCode            string                  `json:"skuCode"`
	Barcode            string                  `json:"barcode"`
	Price              float64                 `json:"price"`
	ComparePrice       *float64                `json:"comparePrice"`
	CostPrice          *float64                `json:"costPrice"`
	Image              string                  `json:"image"`
	OptionValues       json.RawMessage         `json:"optionValues"`
	SKULines           []VariantSKULineResp    `json:"skuLines"`
	Enabled            bool                    `json:"enabled"`
	Sort               int                     `json:"sort"`
	Available          int                     `json:"available"`
	WarehouseAvailable int                     `json:"warehouseAvailable"`
	AvailabilityKnown  bool                    `json:"-"`
	StockLimit         *int                    `json:"stockLimit"`
	StockTotal         int                     `json:"stockTotal"`
	CreatedAt          utils.JSONTime          `json:"createdAt"`
	UpdatedAt          utils.JSONTime          `json:"updatedAt"`

	// BelowCost 是「售价低于 SKU 构成当前成本合计」的事实，
	// 只在工程开启成本提醒且该变体命中时由 service 标记，界面据此提示。
	BelowCost bool `json:"belowCost"`
}

type GenerateVariantsResp struct {
	ProductID string `json:"productId"`

	Total int `json:"total"`

	Created int `json:"created"`

	Adopted int `json:"adopted"`

	Skipped int `json:"skipped"`

	Variants []*VariantResp `json:"variants"`
}

type ListResp struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Slug         string         `json:"slug"`
	Status       string         `json:"status"`
	Images       []string       `json:"images"`
	PriceMin     float64        `json:"priceMin"`
	PriceMax     float64        `json:"priceMax"`
	VariantCount int            `json:"variantCount"`
	UpdatedAt    utils.JSONTime `json:"updatedAt"`
}

// VariantSKULineResp 是变量 SKU 构成一项（对外 JSON）。
type VariantSKULineResp struct {
	SKUCode string `json:"skuCode"`
	Qty     int    `json:"qty"`
}
