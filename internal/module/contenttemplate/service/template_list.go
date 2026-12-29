package contenttemplateservice

import (
	"context"
	"sort"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
)

// TemplateListReader 读取模板列表与引用影响。
type TemplateListReader interface {
	List(context.Context, *contenttemplatedto.ListReq) ([]*contenttemplatedto.TemplateResp, error)
	Impact(context.Context, *contenttemplatedto.ImpactReq) (*contenttemplatedto.ImpactResp, error)
}

// TemplateList 汇总符合筛选条件的模板及其引用事实。
type TemplateList struct {
	Templates []contenttemplatedto.TemplateListRowResp
	Impact    *contenttemplatedto.ImpactResp
	ImpactErr error
}

// ListWithImpact 读取模板及引用。引用反查失败时，仍交付列表与失败事实。
func ListWithImpact(ctx context.Context, reader TemplateListReader, req *contenttemplatedto.ListReq, category string, resolve func(context.Context, string, string) (string, facing.Msg)) (*TemplateList, error) {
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
	rows := templateRows(ctx, filterTemplatesByCategory(templates, category), contentTemplateRefsByTemplate(refs), req.ProjectID, resolve)
	return &TemplateList{Templates: rows, Impact: impact, ImpactErr: impactErr}, nil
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

// 同一请求、同一工程与实体类型只读取一次样例，空结果与失败也复用。
func templateRows(ctx context.Context, list []*contenttemplatedto.TemplateResp, refsByTemplate map[string]*contenttemplatedto.ContentTemplateImpactRow, projectID string, resolve func(context.Context, string, string) (string, facing.Msg)) []contenttemplatedto.TemplateListRowResp {
	rows := make([]contenttemplatedto.TemplateListRowResp, 0, len(list))
	type sampleKey struct{ project, entity string }
	type sampleResult struct {
		id   string
		note facing.Msg
	}
	samples := map[sampleKey]sampleResult{}
	for _, t := range list {
		if t == nil {
			continue
		}
		project := strings.TrimSpace(t.ProjectID)
		if project == "" {
			project = projectID
		}
		isStructure := contenttemplatecontract.IsStructureTemplateType(t.EntityType)
		entityless := contenttemplatecontract.IsEntitylessTemplate(t.EntityType, t.TemplateRole)
		var sample sampleResult
		if !entityless {
			key := sampleKey{project, strings.TrimSpace(t.EntityType)}
			var found bool
			sample, found = samples[key]
			if !found {
				sample.id, sample.note = resolve(ctx, key.project, key.entity)
				samples[key] = sample
			}
		}
		refs := refsByTemplate[t.ID]
		if refs == nil {
			refs = &contenttemplatedto.ContentTemplateImpactRow{Pages: []contenttemplatedto.ContentTemplatePageRef{}, Instances: []contenttemplatedto.ContentTemplateInstanceRef{}}
		}
		cond := contenttemplatecontract.ParseTemplateConditions(t.Conditions)
		rows = append(rows, contenttemplatedto.TemplateListRowResp{
			ID: t.ID, Name: t.Name, EntityType: t.EntityType,
			TemplateRole: t.TemplateRole,
			DraftVersion: t.DraftVersion, UpdatedAt: t.UpdatedAt,

			IsStructure: isStructure,
			Type:        contenttemplateenums.EntityTypeLabel(t.EntityType),
			Role:        contenttemplateenums.TemplateRoleLabel(t.TemplateRole),
			IsDefault:   t.IsDefault,

			Priority:          t.Priority,
			HasConditions:     !cond.IsEmpty(),
			CondCategoryCount: len(cond.CategoryIDs),
			CondBrandCount:    len(cond.BrandIDs),
			CondTagCount:      len(cond.Tags),
			CategoryIDsRaw:    strings.Join(cond.CategoryIDs, ", "),
			BrandIDsRaw:       strings.Join(cond.BrandIDs, ", "),
			TagsRaw:           strings.Join(cond.Tags, ", "),

			ProjectID: project, CanPreview: entityless || sample.id != "", SampleID: sample.id, SampleNote: sample.note,

			RefPages:         refs.Pages,
			RefInstances:     refs.Instances,
			RefCount:         refs.Count,
			RefPageCount:     len(refs.Pages),
			RefInstanceCount: len(refs.Instances),
		})
	}
	return rows
}

func contentTemplateRefsByTemplate(grouped map[string][]contenttemplatedto.TemplateReference) map[string]*contenttemplatedto.ContentTemplateImpactRow {
	out := make(map[string]*contenttemplatedto.ContentTemplateImpactRow, len(grouped))
	for id, refs := range grouped {
		row := &contenttemplatedto.ContentTemplateImpactRow{Pages: []contenttemplatedto.ContentTemplatePageRef{}, Instances: []contenttemplatedto.ContentTemplateInstanceRef{}}
		out[id] = row
		for _, ref := range refs {
			slots := contentTemplateSlotsLabel(ref.Slots)
			switch ref.Kind {
			case contenttemplatedto.ReferenceKindPage:
				label := strings.TrimSpace(ref.PageTitle)
				if label == "" {
					label = strings.TrimSpace(ref.PagePath)
				}
				if label == "" {
					label = ref.PageID
				}
				row.Pages = append(row.Pages, contenttemplatedto.ContentTemplatePageRef{
					Label: label, Path: strings.TrimSpace(ref.PagePath), Slots: slots,

					PageID: ref.PageID,
				})
			case contenttemplatedto.ReferenceKindInstance:
				label := strings.TrimSpace(ref.URLPath)
				if label == "" {
					label = strings.TrimSpace(ref.EntityType + " " + ref.EntityID)
				}
				row.Instances = append(row.Instances, contenttemplatedto.ContentTemplateInstanceRef{
					Label: label, Entity: strings.TrimSpace(ref.EntityType + " " + ref.EntityID),
					Path: strings.TrimSpace(ref.URLPath), Slots: slots,
				})
			}
		}
		row.Count = len(row.Pages) + len(row.Instances)
	}
	return out
}

// contentTemplateSlotsLabel 把槽位名折成 LabelPair 列表：取词归模板，
// 服务只交「这是哪个槽位」的事实。未知槽位用原值作兜底。
func contentTemplateSlotsLabel(slots []string) []contenttemplateenums.LabelPair {
	if len(slots) == 0 {
		return nil
	}
	out := make([]contenttemplateenums.LabelPair, 0, len(slots))
	for _, slot := range slots {
		switch slot {
		case builder.SlotHeader:
			out = append(out, contenttemplateenums.LabelSlotHeader)
		case builder.SlotFooter:
			out = append(out, contenttemplateenums.LabelSlotFooter)
		case "announcement":
			out = append(out, contenttemplateenums.LabelSlotAnnouncement)
		case "popup":
			out = append(out, contenttemplateenums.LabelSlotPopup)
		default:
			out = append(out, contenttemplateenums.LabelPair{Fallback: slot})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Fallback < out[j].Fallback })
	return out
}
