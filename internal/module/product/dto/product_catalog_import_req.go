package productdto

import json "go_wp/pkg/jsonx"

// ImportCatalogReq 整批固定一个工程、一个站点和一个计价币种。客户端不能指定对象 ID 或发布状态。
type ImportCatalogReq struct {
	ProjectID  string                `json:"projectId" binding:"required,uuid"`
	SiteID     string                `json:"siteId" binding:"required,uuid"`
	Currency   string                `json:"currency" binding:"required,len=3"`
	Attributes []CatalogAttributeReq `json:"attributes" binding:"required,min=1,max=200,dive"`
	Products   []CatalogProductReq   `json:"products" binding:"required,min=1,max=100,dive"`
	OperatorID string                `json:"-"`
}

type CatalogAttributeReq struct {
	Key         string            `json:"key" binding:"required,max=80"`
	Name        string            `json:"name" binding:"required,max=100"`
	IsVariation bool              `json:"isVariation"`
	Values      []CatalogValueReq `json:"values" binding:"required,min=1,max=100,dive"`
}

type CatalogValueReq struct {
	Key     string `json:"key" binding:"required,max=80"`
	Label   string `json:"label" binding:"required,max=120"`
	Sort    int    `json:"sort"`
	Enabled bool   `json:"enabled"`
}

type CatalogProductReq struct {
	Name        string `json:"name" binding:"required,max=200"`
	Subtitle    string `json:"subtitle" binding:"max=500"`
	Description struct {
		HTML string `json:"html" binding:"max=20000"`
	} `json:"description"`
	SKU            string              `json:"sku" binding:"required,max=100"`
	Slug           string              `json:"slug" binding:"required,max=200"`
	ProductType    string              `json:"productType" binding:"required,eq=variable"`
	Unit           string              `json:"unit" binding:"max=24"`
	SEOTitle       string              `json:"seoTitle" binding:"max=200"`
	SEODescription string              `json:"seoDescription" binding:"max=500"`
	Images         []string            `json:"images" binding:"required,min=1,max=20,dive,required,max=2048"`
	ImageAlts      []string            `json:"imageAlts" binding:"required,min=1,max=20,dive,required,max=200"`
	DefaultImage   string              `json:"defaultImage" binding:"required,max=2048"`
	DefaultPrice   json.RawMessage     `json:"defaultPrice" binding:"required"`
	AttributeKeys  []string            `json:"attributeKeys" binding:"required,min=1,max=8,dive,required,max=80"`
	Variants       []CatalogVariantReq `json:"variants" binding:"required,min=1,max=200,dive"`
}

type CatalogVariantReq struct {
	SKUCode      string            `json:"skuCode" binding:"required,max=100"`
	Price        json.RawMessage   `json:"price" binding:"required"`
	Enabled      bool              `json:"enabled"`
	StockLimit   *int              `json:"stockLimit,omitempty" binding:"omitempty,gte=0,lte=2147483647"`
	OptionValues map[string]string `json:"optionValues" binding:"required,min=1,max=8"`
}

type ImportCatalogResp struct {
	Products []CatalogProductRefResp `json:"products"`
	Created  int                     `json:"created"`
}

type CatalogProductRefResp struct {
	ID   string `json:"id"`
	SKU  string `json:"sku"`
	Slug string `json:"slug"`
}

type ExportCatalogReq struct {
	ProjectID string `form:"projectId" binding:"required,uuid"`
	SiteID    string `form:"siteId" binding:"required,uuid"`
}

// 导出与导入使用同一可移植格式，不含工程、站点、操作人或后台 ID。
type ExportCatalogResp struct {
	Currency   string                `json:"currency"`
	Attributes []CatalogAttributeReq `json:"attributes"`
	Products   []CatalogProductReq   `json:"products"`
}
