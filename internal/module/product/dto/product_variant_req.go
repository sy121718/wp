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

type SaveVariantListReq struct {
	ProductID string `json:"productId" form:"productId" binding:"required"`

	ProjectID string `json:"projectId" form:"projectId"`

	WarehouseID string `json:"warehouseId" form:"warehouseId"`

	Rows []VariantListResp `json:"rows" form:"-"`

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
	ProjectID     string `form:"projectId"`
	ProductID     string `form:"productId" binding:"required"`
	AttributeName string `form:"attributeName"`
	SKUText       string `form:"skuText"`
}

// ToReq 把换行/逗号分隔的 SKU 文本拆成编码列表。
func (f *SynthesizeVariantsFormReq) ToReq() *SynthesizeVariantsReq {
	codes := make([]string, 0)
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
