package productdto

import json "go_wp/pkg/jsonx"

type VariantOptionResp struct {
	VariantID   string   `json:"variantId"`
	SKUCode     string   `json:"skuCode"`
	ProductID   string   `json:"productId"`
	ProductName string   `json:"productName"`
	Price       float64  `json:"price"`
	CostPrice   *float64 `json:"costPrice"`
	Enabled     bool     `json:"enabled"`
}

type VariantPreviewResp struct {
	VariantID    string          `json:"variantId"`
	OptionValues json.RawMessage `json:"optionValues"`
	SKUCode      string          `json:"skuCode"`
}

// PreviewVariantResp 的移除位置基于请求快照，从零开始；Rows 只含应追加的组合。
type PreviewVariantResp struct {
	ProductID     string               `json:"productId"`
	Mode          string               `json:"mode"`
	Total         int                  `json:"total"`
	Skipped       int                  `json:"skipped"`
	RemoveIndices []int                `json:"removeIndices"`
	Rows          []VariantPreviewResp `json:"rows"`
}

type SaveVariantListResp struct {
	ProductID string `json:"productId"`

	Created int `json:"created"`
	Updated int `json:"updated"`
	Deleted int `json:"deleted"`

	Variants []*VariantResp `json:"variants"`
}
