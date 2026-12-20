package productdto

import (
	"net/url"

	json "go_wp/pkg/jsonx"
)

type CreateReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	Name      string `json:"name" form:"name" binding:"required"`
	Subtitle  string `json:"subtitle" form:"subtitle"`

	Description json.RawMessage `json:"description" form:"-"`
	Slug        string          `json:"slug" form:"slug"`

	SKUCode string `json:"sku" form:"sku"`

	ProductType string `json:"productType" form:"productType"`

	SimpleSKULines []SKULineReq `json:"simpleSkuLines" form:"simpleSkuLines"`

	BundleConfig json.RawMessage `json:"bundleConfig" form:"-"`

	Unit           string   `json:"unit" form:"unit"`
	Weight         *float64 `json:"weight" form:"weight"`
	SEOTitle       string   `json:"seoTitle" form:"seoTitle"`
	SEODescription string   `json:"seoDescription" form:"seoDescription"`
	Images         []string `json:"images" form:"images"`

	ImageAlts []string `json:"imageAlts" form:"imageAlts"`

	AttributeIDs []string `json:"attributeIds" form:"attributeIds"`
	CategoryIDs  []string `json:"categoryIds" form:"categoryIds"`

	PrimaryCategoryID string   `json:"primaryCategoryId" form:"primaryCategoryId"`
	TagIDs            []string `json:"tagIds" form:"tagIds"`
	RelatedIDs        []string `json:"relatedIds" form:"relatedIds"`

	BrandID      string          `json:"brandId" form:"brandId"`
	ExtraBlockID string          `json:"extraBlockId" form:"extraBlockId"`
	DefaultPrice *float64        `json:"defaultPrice" form:"defaultPrice"`
	DefaultImage string          `json:"defaultImage" form:"defaultImage"`
	Metadata     json.RawMessage `json:"metadata" form:"-"`

	// TargetSiteIDs / TargetSitesPresent 用于区分「请求未带投放区」与「用户主动取消全部投放」。
	TargetSiteIDs      []string `json:"targetSiteIds" form:"targetSiteIds"`
	TargetSitesPresent string   `json:"targetSitesPresent" form:"targetSitesPresent"`

	OperatorID string `json:"-" form:"-"`
}

type UpdateReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	ProjectID string  `json:"projectId" form:"projectId"`
	Name      *string `json:"name" form:"name"`
	Subtitle  *string `json:"subtitle" form:"subtitle"`

	Description json.RawMessage `json:"description" form:"-"`
	Slug        *string         `json:"slug" form:"slug"`

	SKUCode        *string  `json:"sku" form:"sku"`
	Status         *string  `json:"status" form:"status"`
	Unit           *string  `json:"unit" form:"unit"`
	Weight         *float64 `json:"weight" form:"weight"`
	SEOTitle       *string  `json:"seoTitle" form:"seoTitle"`
	SEODescription *string  `json:"seoDescription" form:"seoDescription"`
	Images         []string `json:"images" form:"images"`

	ImageAlts []string `json:"imageAlts" form:"imageAlts"`

	AttributeIDs []string `json:"attributeIds" form:"attributeIds"`
	CategoryIDs  []string `json:"categoryIds" form:"categoryIds"`

	PrimaryCategoryID *string         `json:"primaryCategoryId" form:"primaryCategoryId"`
	TagIDs            []string        `json:"tagIds" form:"tagIds"`
	RelatedIDs        []string        `json:"relatedIds" form:"relatedIds"`
	BrandID           *string         `json:"brandId" form:"brandId"`
	ExtraBlockID      *string         `json:"extraBlockId" form:"extraBlockId"`
	DefaultPrice      *float64        `json:"defaultPrice" form:"defaultPrice"`
	DefaultImage      *string         `json:"defaultImage" form:"defaultImage"`
	Metadata          json.RawMessage `json:"metadata" form:"-"`
	CustomAttributes  json.RawMessage `json:"customAttributes" form:"-"`
	BundleConfig      json.RawMessage `json:"bundleConfig" form:"-"`

	// 数值缺失表示不修改；清空与对应数值不能同时提交。
	ClearDefaultPrice bool `json:"clearDefaultPrice" form:"-"`
	ClearWeight       bool `json:"clearWeight" form:"-"`

	// TargetSiteIDs / TargetSitesPresent 用于区分「请求未带投放区」与「用户主动取消全部投放」。
	TargetSiteIDs      []string `json:"targetSiteIds" form:"targetSiteIds"`
	TargetSitesPresent string   `json:"targetSitesPresent" form:"targetSitesPresent"`

	OperatorID string `json:"-" form:"-"`
}

type GetReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	ID        string `form:"id" binding:"required"`
}

type ListReq struct {
	ProjectID   string   `form:"projectId"`
	Keyword     string   `form:"keyword"`
	Status      string   `form:"-"`
	Statuses    []string `form:"status"`
	CategoryID  string   `form:"-"`
	CategoryIDs []string `form:"categoryId"`
	BrandID     string   `form:"-"`
	BrandIDs    []string `form:"brandId"`
	TagID       string   `form:"-"`
	TagIDs      []string `form:"tagId"`
	// AttrKey / AttrValue 按变体选项筛商品（属性 key + 值 key），两者都非空才生效。
	AttrKey   string `form:"attrKey"`
	AttrValue string `form:"attrValue"`
	Page      int    `form:"page"`
	Size      int    `form:"size"`
	// IDs 是页面可见范围过滤，只由服务端填充。
	IDs []string `form:"-" json:"-"`
}

// ProductAssignFormReq 是商品分配表单：管理员与角色都可多选。
type ProductAssignFormReq struct {
	ProjectID string   `form:"projectId"`
	RecordID  string   `form:"recordId"`
	AdminIDs  []uint64 `form:"adminIds"`
	RoleCodes []string `form:"roleCodes"`
}

type DeleteReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	ProjectID string `json:"projectId" form:"projectId"`

	OperatorID string `json:"-" form:"-"`
}

type CreateVariantReq struct {
	ProductID string `json:"productId" form:"productId" binding:"required"`

	ProjectID    string   `json:"projectId" form:"projectId"`
	SKUCode      string   `json:"skuCode" form:"skuCode"`
	Barcode      string   `json:"barcode" form:"barcode"`
	Price        *float64 `json:"price" form:"price"`
	ComparePrice *float64 `json:"comparePrice" form:"comparePrice"`
	Image        string   `json:"image" form:"image"`

	OptionValues json.RawMessage `json:"optionValues" form:"-"`
	Enabled      *bool           `json:"enabled" form:"enabled"`
	Sort         int             `json:"sort" form:"sort"`

	SKULines []SKULineReq `json:"skuLines" form:"skuLines"`

	OperatorID string `json:"-" form:"-"`
}

type UpdateVariantReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	ProjectID    string   `json:"projectId" form:"projectId"`
	SKUCode      *string  `json:"skuCode" form:"skuCode"`
	Barcode      *string  `json:"barcode" form:"barcode"`
	Price        *float64 `json:"price" form:"price"`
	ComparePrice *float64 `json:"comparePrice" form:"comparePrice"`
	Image        *string  `json:"image" form:"image"`

	OptionValues json.RawMessage `json:"optionValues" form:"-"`
	SKULines        []SKULineReq `json:"skuLines" form:"skuLines"`
	StockLimit      *int         `json:"stockLimit" form:"stockLimit"`
	ClearStockLimit bool         `json:"clearStockLimit" form:"clearStockLimit"`
	Enabled         *bool        `json:"enabled" form:"enabled"`
	Sort         *int            `json:"sort" form:"sort"`

	OperatorID string `json:"-" form:"-"`
}

type DeleteVariantReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	ProjectID string `json:"projectId" form:"projectId"`

	OperatorID string `json:"-" form:"-"`
}

type VariantSelectionReq struct {
	AttributeID string   `json:"attributeId" form:"attributeId"`
	ValueIDs    []string `json:"valueIds" form:"valueIds"`
}

type GenerateVariantsReq struct {
	ProductID string `json:"productId" form:"productId" binding:"required"`

	ProjectID  string                `json:"projectId" form:"projectId"`
	Selections []VariantSelectionReq `json:"selections" form:"selections"`

	OperatorID string `json:"-" form:"-"`
}

func (r *CreateVariantReq) BindForm(vals url.Values) error {
	return bindRawJSONField(vals, "optionValues", &r.OptionValues)
}

func (r *UpdateVariantReq) BindForm(vals url.Values) error {
	return bindRawJSONField(vals, "optionValues", &r.OptionValues)
}

// SKULineReq 是变量的 SKU 构成一项：SKU 编码 × 数量（商品域不含仓库与成本）。
type SKULineReq struct {
	SKUCode string `json:"skuCode" form:"skuCode"`
	Qty     int    `json:"qty" form:"qty"`
}

// OpenAPIProjectQueryReq 是 Open API v1 按工程隔离查询商品的查询参数。
type OpenAPIProjectQueryReq struct {
	ProjectID string `form:"projectId" binding:"required"`
}

// OpenAPIProductPatchReq 是 Open API v1 局部更新商品的 JSON 入参。
type OpenAPIProductPatchReq struct {
	ProjectID         string          `json:"projectId"`
	Name              *string         `json:"name"`
	Subtitle          *string         `json:"subtitle"`
	Description       json.RawMessage `json:"description"`
	Slug              *string         `json:"slug"`
	SKUCode           *string         `json:"sku"`
	Status            *string         `json:"status"`
	Unit              *string         `json:"unit"`
	Weight            *float64        `json:"weight"`
	SEOTitle          *string         `json:"seoTitle"`
	SEODescription    *string         `json:"seoDescription"`
	Images            []string        `json:"images"`
	ImageAlts         []string        `json:"imageAlts"`
	AttributeIDs      []string        `json:"attributeIds"`
	CategoryIDs       []string        `json:"categoryIds"`
	PrimaryCategoryID *string         `json:"primaryCategoryId"`
	TagIDs            []string        `json:"tagIds"`
	RelatedIDs        []string        `json:"relatedIds"`
	BrandID           *string         `json:"brandId"`
	ExtraBlockID      *string         `json:"extraBlockId"`
	DefaultPrice      *float64        `json:"defaultPrice"`
	DefaultImage      *string         `json:"defaultImage"`
	Metadata          json.RawMessage `json:"metadata"`
	ClearDefaultPrice bool            `json:"clearDefaultPrice"`
	ClearWeight       bool            `json:"clearWeight"`
}
