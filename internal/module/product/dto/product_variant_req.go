package productdto

import (
	"net/url"
	"strings"

	productenums "go_wp/internal/module/product/enums"
	json "go_wp/pkg/jsonx"
)

type ListVariantOptionReq struct {
	ProjectID string `form:"projectId"`
	Keyword   string `form:"keyword"`
}

type PreviewVariantReq struct {
	ProductID  string                `json:"productId" form:"productId" binding:"required"`
	ProjectID  string                `json:"projectId" form:"projectId"`
	Selections []VariantSelectionReq `json:"selections" form:"selections"`

	WarehouseID string `json:"warehouseId" form:"warehouseId"`

	ExistingOptionValues []json.RawMessage `json:"existingOptionValues" form:"existingOptionValues"`
	IgnoreExisting       bool              `json:"ignoreExisting" form:"ignoreExisting"`
}

// VariantWriteRowReq 是变体清单整批保存的单行请求。
// 只带客户端可决定的字段：已有行的变体 ID、SKU 编码、规格值。
// 价格、库存、可用性由服务端另算，不复用列表响应对象。
type VariantWriteRowReq struct {
	VariantID    string          `json:"variantId" form:"variantId"`
	SKUCode      string          `json:"skuCode" form:"skuCode"`
	Price        *float64        `json:"price" form:"-"`
	ComparePrice *float64        `json:"comparePrice" form:"-"`
	ClearCompare bool            `json:"clearCompare" form:"-"`
	Enabled      *bool           `json:"enabled" form:"-"`
	OptionValues json.RawMessage `json:"optionValues" form:"-"`
}

type SaveVariantListReq struct {
	ProductID string `json:"productId" form:"productId" binding:"required"`

	ProjectID string `json:"projectId" form:"projectId"`

	WarehouseID string `json:"warehouseId" form:"warehouseId"`

	Rows []VariantWriteRowReq `json:"rows" form:"-"`

	OperatorID string `json:"-" form:"-"`
}

// SynthesizeVariantsReq 从 SKU 目录多选合成变量。
type SynthesizeVariantsReq struct {
	ProjectID     string   `json:"projectId" form:"projectId"`
	ProductID     string   `json:"productId" form:"productId" binding:"required"`
	AttributeName string   `json:"attributeName" form:"attributeName"`
	SKUCodes      []string `json:"skuCodes" form:"skuCodes"`
}

// BulkVariantPriceReq 给多个变量一次设价。
type BulkVariantPriceReq struct {
	ProjectID    string   `json:"projectId" form:"projectId"`
	ProductID    string   `json:"productId" form:"productId" binding:"required"`
	VariantIDs   []string `json:"variantIds" form:"variantIds"`
	Price        float64  `json:"price" form:"price,trim"`
	ComparePrice *float64 `json:"comparePrice" form:"comparePrice,omitblank"`
	ClearCompare bool     `json:"clearCompare" form:"clearCompare,checkbox=1"`
	Note         string   `json:"-" form:"-"`
	OperatorID   string   `json:"-" form:"-"`
}

// 价格允许显式零值，不能把缺失或空白当作零元。
func (r *BulkVariantPriceReq) ValidatePresence(vals url.Values) error {
	if strings.TrimSpace(vals.Get("price")) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	return nil
}

func (r *SaveVariantListReq) Validate() error {
	for _, row := range r.Rows {
		if err := validateVariantPrices(row.Price, row.ComparePrice); err != nil {
			return err
		}
	}
	return nil
}

func (r *BulkVariantPriceReq) Validate() error {
	return validateVariantPrices(&r.Price, r.ComparePrice)
}

// VariantQuickEditFormReq 是商品编辑页单行变体抽屉表单请求。
type VariantQuickEditFormReq struct {
	ID              string   `form:"id" binding:"required"`
	ProjectID       string   `form:"projectId"`
	SKUCode         string   `form:"skuCode"`
	Price           *float64 `form:"price"`
	ComparePrice    *float64 `form:"comparePrice,omitblank"`
	Image           *string  `form:"image"`
	Enabled         string   `form:"enabled"`
	ManageStock     string   `form:"manageStock"`
	WarehouseSKU    string   `form:"warehouseSku"`
	SKUQty          *int     `form:"skuQty,omitblank"`
	ClearCompare    bool     `form:"-" formBlank:"comparePrice"`
	ClearStockLimit bool     `form:"-" formBlank:"stockLimit"`
	StockLimit      *int     `form:"stockLimit,omitblank"`
}

// 快捷编辑允许只提交开关或指定字段。空价格不能当成明确的零售价。
func (f *VariantQuickEditFormReq) ValidatePresence(vals url.Values) error {
	if values, ok := vals["enabled"]; ok && (len(values) != 1 || (values[0] != "0" && values[0] != "1")) {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if vals.Has("price") && strings.TrimSpace(vals.Get("price")) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	return nil
}

func (f *VariantQuickEditFormReq) Validate() error {
	if f.ManageStock == "1" && ((f.SKUQty != nil && *f.SKUQty < 1) || (f.StockLimit != nil && *f.StockLimit < 0)) {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	return validateVariantPrices(f.Price, f.ComparePrice)
}
