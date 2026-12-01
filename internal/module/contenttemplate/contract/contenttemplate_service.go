package contenttemplatecontract

import (
	"context"
	json "go_wp/pkg/jsonx"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
)

const (
	TemplateRoleDetail = "detail"

	TemplateRoleArchive = "archive"

	TemplateRoleCart = "cart"

	TemplateRoleCheckout = "checkout"

	TemplateRoleOrders = "orders"

	TemplateRoleNotFound = "404"

	TemplateRoleSearch = "search"

	TemplateRoleAccount = "account"
)

const (
	EntityTypeHeader = "header"

	EntityTypeFooter = "footer"

	EntityTypeAnnouncement = "announcement"

	EntityTypePopup = "popup"

	EntityTypeCommerce = "commerce"

	EntityTypeSystem = "system"
)

func IsStructureTemplateType(entityType string) bool {
	switch strings.TrimSpace(entityType) {
	case EntityTypeHeader, EntityTypeFooter, EntityTypeAnnouncement, EntityTypePopup:
		return true
	default:
		return false
	}
}

// IsEntitylessTemplate 判断模板是否无需绑定具体实体即可直接在工作台预览和编辑。
func IsEntitylessTemplate(entityType, role string) bool {
	et := strings.TrimSpace(entityType)
	r := strings.TrimSpace(role)
	if IsStructureTemplateType(et) {
		return true
	}
	return et == EntityTypeCommerce || et == EntityTypeSystem || r == TemplateRoleArchive
}

type ContentTemplateService interface {
	Create(ctx context.Context, req *contenttemplatedto.CreateReq) (res *contenttemplatedto.TemplateResp, err error)

	Update(ctx context.Context, req *contenttemplatedto.UpdateReq) (res *contenttemplatedto.TemplateResp, err error)

	Delete(ctx context.Context, req *contenttemplatedto.DeleteReq) (err error)

	// BulkDelete 在同一事务里删除整批模板：任一失败整批拒绝，不逐条回执。
	BulkDelete(ctx context.Context, req *contenttemplatedto.BulkDeleteReq) error

	Get(ctx context.Context, req *contenttemplatedto.GetReq) (res *contenttemplatedto.TemplateResp, err error)

	GetScoped(ctx context.Context, projectID, id string) (res *contenttemplatedto.TemplateResp, err error)

	List(ctx context.Context, req *contenttemplatedto.ListReq) (list []*contenttemplatedto.TemplateResp, err error)

	Activate(ctx context.Context, req *contenttemplatedto.ActivateReq) (res *contenttemplatedto.TemplateResp, err error)

	UpdateConditions(ctx context.Context, req *contenttemplatedto.UpdateConditionsReq) (res *contenttemplatedto.TemplateResp, err error)

	ResolveTemplate(ctx context.Context, entityType string) (res *ResolvedTemplate, err error)

	ResolveTemplateByID(ctx context.Context, templateID string) (res *ResolvedTemplate, err error)

	ResolveTemplateByRole(ctx context.Context, entityType, role string) (res *ResolvedTemplate, err error)

	ResolveTemplateScoped(ctx context.Context, projectID, entityType string) (res *ResolvedTemplate, err error)

	ResolveTemplateByRoleScoped(ctx context.Context, projectID, entityType, role string) (res *ResolvedTemplate, err error)

	ResolveTemplateForAttributesScoped(ctx context.Context, projectID, entityType, role string, attrs MatchAttributes) (res *ResolvedTemplate, err error)

	ResolveTemplateByIDScoped(ctx context.Context, projectID, templateID string) (res *ResolvedTemplate, err error)

	ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error)

	Impact(ctx context.Context, req *contenttemplatedto.ImpactReq) (res *contenttemplatedto.ImpactResp, err error)
}

// TemplateConditions 描述模板的条件分发规则：
// 非空维度之间取 AND（全部满足才命中），同维度多个值之间取 OR（命中其一即可）。
type TemplateConditions struct {
	CategoryIDs []string `json:"categoryIds,omitempty"`
	BrandIDs    []string `json:"brandIds,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// IsEmpty 报告条件规则是否为空（全空则作为普通/默认模板，不参与条件抢占）。
func (c TemplateConditions) IsEmpty() bool {
	return len(c.CategoryIDs) == 0 && len(c.BrandIDs) == 0 && len(c.Tags) == 0
}

// MatchAttributes 表示待匹配实体（例如商品或文章）的分类、品牌与标签属性。
type MatchAttributes struct {
	CategoryIDs []string
	BrandID     string
	Tags        []string
}

// ParseTemplateConditions 解析 JSON 形式的分发条件并规范化去重。
func ParseTemplateConditions(raw []byte) TemplateConditions {
	var c TemplateConditions
	if len(raw) == 0 {
		return c
	}
	_ = json.Unmarshal(raw, &c)
	c.CategoryIDs = normalizeCondTokens(c.CategoryIDs)
	c.BrandIDs = normalizeCondTokens(c.BrandIDs)
	c.Tags = normalizeCondTokens(c.Tags)
	return c
}

// MatchConditions 判断实体属性是否满足条件规则；条件全空返回 false。
func MatchConditions(cond TemplateConditions, attrs MatchAttributes) bool {
	cond.CategoryIDs = normalizeCondTokens(cond.CategoryIDs)
	cond.BrandIDs = normalizeCondTokens(cond.BrandIDs)
	cond.Tags = normalizeCondTokens(cond.Tags)
	if cond.IsEmpty() {
		return false
	}
	if len(cond.CategoryIDs) > 0 && !anyMatchFold(cond.CategoryIDs, attrs.CategoryIDs) {
		return false
	}
	if len(cond.BrandIDs) > 0 && !anyMatchFold(cond.BrandIDs, []string{attrs.BrandID}) {
		return false
	}
	if len(cond.Tags) > 0 && !anyMatchFold(cond.Tags, attrs.Tags) {
		return false
	}
	return true
}

func normalizeCondTokens(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, v := range in {
		t := strings.TrimSpace(v)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func anyMatchFold(targets, actuals []string) bool {
	for _, a := range actuals {
		at := strings.TrimSpace(a)
		if at == "" {
			continue
		}
		for _, want := range targets {
			if strings.EqualFold(at, want) {
				return true
			}
		}
	}
	return false
}

type (
	CreateReq = contenttemplatedto.CreateReq
	GetReq    = contenttemplatedto.GetReq
	ListReq   = contenttemplatedto.ListReq

	TemplateResp = contenttemplatedto.TemplateResp
)

type ResolvedTemplate struct {
	TemplateID string

	VersionID string

	Version int64

	TemplateName string

	EntityType string

	TemplateRole string

	Document json.RawMessage
}
