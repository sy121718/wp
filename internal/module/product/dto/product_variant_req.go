package productdto

import (
	"math"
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
	if err != nil || math.IsNaN(price) || math.IsInf(price, 0) || price < 0 {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	if rawCmp := strings.TrimSpace(f.ComparePrice); rawCmp != "" {
		cp, cerr := strconv.ParseFloat(rawCmp, 64)
		if cerr != nil || math.IsNaN(cp) || math.IsInf(cp, 0) || cp < 0 {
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

// VariantQuickEditFormReq 是商品编辑页单行变体抽屉表单请求。
type VariantQuickEditFormReq struct {
	ID           string `form:"id" binding:"required"`
	ProjectID    string `form:"projectId"`
	SKUCode      string `form:"skuCode"`
	Price        string `form:"price"`
	ComparePrice string `form:"comparePrice"`
	Image        string `form:"image"`
	Enabled      string `form:"enabled"`
	ManageStock  string `form:"manageStock"`
	WarehouseSKU string `form:"warehouseSku"`
	SKUQty       string `form:"skuQty"`
	StockLimit   string `form:"stockLimit"`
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
	if raw := strings.TrimSpace(f.Price); raw != "" {
		p := atofSafe(raw)
		req.Price = &p
	}
	if raw := strings.TrimSpace(f.ComparePrice); raw != "" {
		cp := atofSafe(raw)
		req.ComparePrice = &cp
	}
	img := strings.TrimSpace(f.Image)
	req.Image = &img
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
			qty := int(atofSafe(strings.TrimSpace(f.SKUQty)))
			if qty < 1 {
				qty = 1
			}
			req.SKULines = []SKULineReq{{SKUCode: sku, Qty: qty}}
		}
		if raw := strings.TrimSpace(f.StockLimit); raw == "" {
			req.ClearStockLimit = true
		} else {
			limit := int(atofSafe(raw))
			if limit < 0 {
				limit = 0
			}
			req.StockLimit = &limit
		}
	}
	return req
}

func atofSafe(raw string) float64 {
	var out float64
	neg := false
	seen := false
	var frac float64 = 1
	for _, r := range strings.TrimSpace(raw) {
		if r == '-' && !seen {
			neg = true
			continue
		}
		if r == '.' {
			if seen {
				break
			}
			seen = true
			continue
		}
		if r < '0' || r > '9' {
			break
		}
		if seen {
			frac /= 10
			out += float64(r-'0') * frac
		} else {
			out = out*10 + float64(r-'0')
		}
	}
	if neg {
		return -out
	}
	return out
}
