package contenttemplateservice

import (
	"context"
	"strings"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
)

type templateListReader interface {
	List(context.Context, *contenttemplatedto.ListReq) ([]*contenttemplatedto.TemplateResp, error)
	Impact(context.Context, *contenttemplatedto.ImpactReq) (*contenttemplatedto.ImpactResp, error)
}

// TemplateList 汇总符合筛选条件的模板及其引用事实。
type TemplateList struct {
	Templates  []*contenttemplatedto.TemplateResp
	References map[string][]contenttemplatedto.TemplateReference
	Impact     *contenttemplatedto.ImpactResp
	ImpactErr  error
}

// ListWithImpact 读取模板及引用。引用反查失败时，仍交付列表与失败事实。
func ListWithImpact(ctx context.Context, reader templateListReader, req *contenttemplatedto.ListReq, category string) (*TemplateList, error) {
	impact, impactErr := reader.Impact(ctx, &contenttemplatedto.ImpactReq{ProjectID: req.ProjectID})
	if impactErr != nil || impact == nil {
		impact = &contenttemplatedto.ImpactResp{}
	}
	templates, err := reader.List(ctx, req)
	if err != nil {
		return nil, err
	}
	refs := make(map[string][]contenttemplatedto.TemplateReference)
	for _, ref := range impact.References {
		refs[ref.TemplateID] = append(refs[ref.TemplateID], ref)
	}
	return &TemplateList{Templates: filterTemplatesByCategory(templates, category), References: refs, Impact: impact, ImpactErr: impactErr}, nil
}

func filterTemplatesByCategory(list []*contenttemplatedto.TemplateResp, category string) []*contenttemplatedto.TemplateResp {
	cat := strings.TrimSpace(category)
	if cat == "" || cat == "all" {
		return list
	}
	out := make([]*contenttemplatedto.TemplateResp, 0, len(list))
	for _, item := range list {
		if item == nil {
			continue
		}
		switch cat {
		case "structure":
			if contenttemplatemodel.IsStructureTemplateType(item.EntityType) {
				out = append(out, item)
			}
		case "product":
			if item.EntityType == "product" || item.EntityType == "product_category" || item.EntityType == "product_brand" || item.EntityType == "product_tag" {
				out = append(out, item)
			}
		case "article":
			if item.EntityType == "article" || item.EntityType == "article_category" {
				out = append(out, item)
			}
		case "commerce":
			if item.EntityType == contenttemplatemodel.EntityTypeCommerce || item.EntityType == contenttemplatemodel.EntityTypeSystem {
				out = append(out, item)
			}
		default:
			out = append(out, item)
		}
	}
	return out
}
