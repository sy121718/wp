package productdto

import (
	"net/url"
	"strconv"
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

func (r *SaveVariantListReq) BindForm(vals url.Values) error {
	raw := strings.TrimSpace(vals.Get("rows"))
	if raw == "" {
		return nil
	}
	if !json.Valid([]byte(raw)) {
		return &FieldValueError{Field: "rows", Kind: FieldKindJSON}
	}
	if err := json.Unmarshal([]byte(raw), &r.Rows); err != nil {
		return &FieldValueError{Field: "rows", Kind: FieldKindJSON}
	}
	return nil
}

// SynthesizeVariantsReq 从 SKU 目录多选合成变量。
type SynthesizeVariantsReq struct {
	ProjectID     string   `json:"projectId" form:"projectId"`
	ProductID     string   `json:"productId" form:"productId" binding:"required"`
	AttributeName string   `json:"attributeName" form:"attributeName"`
	SKUCodes      []string `json:"skuCodes" form:"skuCodes"`
}

// SynthesizeVariantsFormReq 是「从 SKU 多选合成变量」抽屉表单。
type SynthesizeVariantsFormReq struct {
	ProjectID     string   `form:"projectId"`
	ProductID     string   `form:"productId" binding:"required"`
	AttributeName string   `form:"attributeName"`
	SKUText       string   `form:"skuText"`
	SKUCodes      []string `form:"skuCodes"`
}

// ToReq 把换行/逗号分隔的 SKU 文本拆成编码列表。
func (f *SynthesizeVariantsFormReq) ToReq() *SynthesizeVariantsReq {
	codes := make([]string, 0, len(f.SKUCodes))
	seen := map[string]bool{}
	for _, raw := range f.SKUCodes {
		code := strings.TrimSpace(raw)
		if code != "" && !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	for _, part := range strings.FieldsFunc(f.SKUText, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ' ' || r == '\t'
	}) {
		if code := strings.TrimSpace(part); code != "" {
			codes = append(codes, code)
		}
	}
	return &SynthesizeVariantsReq{
		ProjectID: f.ProjectID, ProductID: f.ProductID,
		AttributeName: strings.TrimSpace(f.AttributeName), SKUCodes: codes,
	}
}

// BulkVariantPriceReq 给多个变量一次设价。
type BulkVariantPriceReq struct {
	ProjectID    string   `json:"projectId" form:"projectId"`
	ProductID    string   `json:"productId" form:"productId" binding:"required"`
	VariantIDs   []string `json:"variantIds" form:"variantIds"`
	Price        float64  `json:"price" form:"price"`
	ComparePrice *float64 `json:"comparePrice" form:"comparePrice"`
	ClearCompare bool     `json:"clearCompare" form:"clearCompare"`
	Note         string   `json:"-" form:"note"`
	OperatorID   string   `json:"-" form:"-"`
}

// BulkVariantPriceFormReq 是变量区批量设价表单（勾选变量）。
type BulkVariantPriceFormReq struct {
	ProjectID    string   `form:"projectId"`
	ProductID    string   `form:"productId" binding:"required"`
	VariantIDs   []string `form:"variantIds"`
	Price        string   `form:"price"`
	ComparePrice string   `form:"comparePrice"`
	ClearCompare string   `form:"clearCompare"`
}

// Validate 严格区分缺省、非法数值与显式 0，拒绝在设价前静默归零。
func (f *BulkVariantPriceFormReq) Validate() error {
	rawPrice := strings.TrimSpace(f.Price)
	if rawPrice == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	price, err := strconv.ParseFloat(rawPrice, 64)
	if err != nil || !inRange(&price, PriceMax) {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if rawCmp := strings.TrimSpace(f.ComparePrice); rawCmp != "" {
		cp, cerr := strconv.ParseFloat(rawCmp, 64)
		if cerr != nil || !inRange(&cp, PriceMax) {
			return productenums.Err(productenums.ErrInvalidParam)
		}
	}
	return nil
}

// ToReq 组装批量设价请求。
func (f *BulkVariantPriceFormReq) ToReq() *BulkVariantPriceReq {
	price, _ := strconv.ParseFloat(strings.TrimSpace(f.Price), 64)
	req := &BulkVariantPriceReq{
		ProjectID: f.ProjectID, ProductID: f.ProductID, VariantIDs: f.VariantIDs,
		Price:        price,
		ClearCompare: f.ClearCompare == "1",
	}
	if v := strings.TrimSpace(f.ComparePrice); v != "" {
		if cp, err := strconv.ParseFloat(v, 64); err == nil {
			req.ComparePrice = &cp
		}
	}
	return req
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
	ComparePrice    *float64 `form:"comparePrice"`
	Image           *string  `form:"image"`
	Enabled         string   `form:"enabled"`
	ManageStock     string   `form:"manageStock"`
	WarehouseSKU    string   `form:"warehouseSku"`
	SKUQty          *int     `form:"skuQty"`
	ClearCompare    bool     `form:"-"`
	ClearStockLimit bool     `form:"-"`
	StockLimit      *int     `form:"stockLimit"`
}

// BindForm 区分只切换启用状态、清除可选字段和显式零值。
func (f *VariantQuickEditFormReq) BindForm(vals url.Values) error {
	if vals.Has("enabled") && (len(vals["enabled"]) != 1 || (f.Enabled != "0" && f.Enabled != "1")) {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if vals.Has("price") && strings.TrimSpace(vals.Get("price")) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if vals.Has("comparePrice") && strings.TrimSpace(vals.Get("comparePrice")) == "" {
		f.ComparePrice = nil
		f.ClearCompare = true
	}
	if !vals.Has("image") {
		f.Image = nil
	}
	if strings.TrimSpace(vals.Get("skuQty")) == "" {
		f.SKUQty = nil
	}
	if vals.Has("stockLimit") {
		if strings.TrimSpace(vals.Get("stockLimit")) == "" {
			f.StockLimit = nil
			f.ClearStockLimit = true
		}
	} else {
		f.StockLimit = nil
		f.ClearStockLimit = false
	}
	return nil
}

func (f *VariantQuickEditFormReq) Validate() error {
	if f.ManageStock == "1" && ((f.SKUQty != nil && *f.SKUQty < 1) || (f.StockLimit != nil && *f.StockLimit < 0)) {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	return validateVariantPrices(f.Price, f.ComparePrice)
}

// ToReq 组装单变体更新请求。
func (f *VariantQuickEditFormReq) ToReq() *UpdateVariantReq {
	req := &UpdateVariantReq{
		ID:        strings.TrimSpace(f.ID),
		ProjectID: strings.TrimSpace(f.ProjectID),
	}
	if code := strings.TrimSpace(f.SKUCode); code != "" {
		req.SKUCode = &code
	}
	req.Price = f.Price
	req.ComparePrice = f.ComparePrice
	req.ClearCompare = f.ClearCompare
	if f.Image != nil {
		img := strings.TrimSpace(*f.Image)
		req.Image = &img
	}
	if raw := strings.TrimSpace(f.Enabled); raw == "1" || raw == "0" {
		en := raw == "1"
		req.Enabled = &en
	}
	switch strings.TrimSpace(f.ManageStock) {
	case "0":
		// 不管理库存（无上限）：清空仓库 SKU 绑定与可售上限。
		req.SKULines = []SKULineReq{}
		req.ClearStockLimit = true
	case "1":
		if sku := strings.TrimSpace(f.WarehouseSKU); sku != "" {
			qty := 1
			if f.SKUQty != nil {
				qty = *f.SKUQty
			}
			req.SKULines = []SKULineReq{{SKUCode: sku, Qty: qty}}
		}
		// 仅当表单实际提交了 stockLimit 时才更新或清空，避免未包含该字段的编辑表单误清空上限。
		req.StockLimit = f.StockLimit
		req.ClearStockLimit = f.ClearStockLimit
	}
	return req
}
