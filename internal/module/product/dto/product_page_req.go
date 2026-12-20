package productdto

import (
	"net/url"
	"sort"
	"strings"

	json "go_wp/pkg/jsonx"
)

const variantSelectionPrefix = "attr:"

func SelectionsFromForm(vals url.Values) []VariantSelectionReq {
	keys := make([]string, 0, len(vals))
	for key := range vals {
		if strings.HasPrefix(key, variantSelectionPrefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	out := make([]VariantSelectionReq, 0, len(keys))
	for _, key := range keys {
		attrID := strings.TrimPrefix(key, variantSelectionPrefix)
		if attrID == "" {
			continue
		}
		out = append(out, VariantSelectionReq{AttributeID: attrID, ValueIDs: vals[key]})
	}
	return out
}

type ScorePanelReq struct {
	ProjectID string `form:"projectId" json:"projectId" binding:"required"`
	ID        string `form:"id" json:"id" binding:"required"`
}

type VariantPreviewFormReq struct {
	ProductID   string `json:"productId" form:"productId"`
	ProjectID   string `json:"projectId" form:"projectId"`
	WarehouseID string `json:"warehouseId" form:"warehouseId"`

	OptionValues   []string `json:"optionValues" form:"optionValues"`
	IgnoreExisting bool     `json:"ignoreExisting" form:"ignoreExisting"`

	Selections []VariantSelectionReq `json:"selections" form:"-"`
}

func (r *VariantPreviewFormReq) BindForm(vals url.Values) error {
	r.Selections = SelectionsFromForm(vals)
	return nil
}

type DetailTemplatePreviewReq struct {
	ProjectID  string `form:"projectId"`
	ProductID  string `form:"productId"`
	TemplateID string `form:"templateId"`
}

type ProductNewPageReq struct {
	ProjectID string `form:"project"`
}

type ProductListPageReq struct {
	ProjectID   string   `form:"project"`
	Keyword     string   `form:"keyword"`
	Statuses    []string `form:"status"`
	CategoryIDs []string `form:"categoryId"`
	BrandIDs    []string `form:"brandId"`
	TagIDs      []string `form:"tagId"`
	// AttrKey / AttrValue 是按变体选项筛商品（如 颜色=黑）：两者都给了才生效。
	AttrKey   string `form:"attrKey"`
	AttrValue string `form:"attrValue"`
	Page      int    `form:"page"`
}

type ProductDetailPageReq struct {
	ProjectID string `form:"project"`

	ProductID string `form:"product"`
}

type ProductEditPageReq struct {
	ProjectID string `form:"project"`

	ProductID string `form:"product"`

	// Lang 是当前编辑语种：非主语言时编辑页锁定非本地化字段、只解锁可翻译槽位。
	Lang string `form:"lang"`
}

// TaxonomyEntityPageReq 是主数据（属性 / 分类 / 品牌 / 标签）新建与编辑页的查询参数。
type TaxonomyEntityPageReq struct {
	ProjectID string `form:"project"`
	ID        string `form:"id"`
}

// ProductDetailTemplateNewPageReq 是命名模板独立新建页的查询串：商品是可选上下文。
type ProductDetailTemplateNewPageReq struct {
	ProjectID string `form:"project"`

	ProductID string `form:"product"`
}

type ProductDetailTemplatePageReq struct {
	ProjectID string `form:"project"`

	ProductID string `form:"product" binding:"required"`
}

type ProductPreviewFrameReq struct {
	ProjectID string `form:"project"`
	ProductID string `form:"productId"`
}

// ProductTemplatePreviewReq 是「前端模板绑定」预览帧的查询参数。
type ProductTemplatePreviewReq struct {
	Project  string `form:"project"`
	Role     string `form:"role"`
	Template string `form:"template"`
}

func (r *VariantPreviewFormReq) ServiceReq() *PreviewVariantReq {
	req := &PreviewVariantReq{
		ProductID:      r.ProductID,
		ProjectID:      r.ProjectID,
		WarehouseID:    r.WarehouseID,
		Selections:     r.Selections,
		IgnoreExisting: r.IgnoreExisting,
	}
	for _, raw := range r.OptionValues {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			req.ExistingOptionValues = append(req.ExistingOptionValues, json.RawMessage(trimmed))
		}
	}
	return req
}

// ProductAssignQueryReq 是商品分配抽屉的查询参数。
type ProductAssignQueryReq struct {
	ProjectID string `form:"projectId"`
	RecordID  string `form:"recordId"`
}
