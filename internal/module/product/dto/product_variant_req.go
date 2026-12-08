package productdto

import (
	"net/url"
	"strings"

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
}

// VariantWriteRowReq 是变体清单整批保存的单行请求。
// 只带客户端可决定的字段：已有行的变体 ID、SKU 编码、规格值。
// 价格、库存、可用性由服务端另算，不复用列表响应对象。
type VariantWriteRowReq struct {
	VariantID    string          `json:"variantId" form:"variantId"`
	SKUCode      string          `json:"skuCode" form:"skuCode"`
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

// ToReq 组装批量设价请求。
func (f *BulkVariantPriceFormReq) ToReq() *BulkVariantPriceReq {
	req := &BulkVariantPriceReq{
		ProjectID: f.ProjectID, ProductID: f.ProductID, VariantIDs: f.VariantIDs,
		Price:        atofSafe(f.Price),
		ClearCompare: f.ClearCompare == "1",
	}
	if v := strings.TrimSpace(f.ComparePrice); v != "" {
		cp := atofSafe(v)
		req.ComparePrice = &cp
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
