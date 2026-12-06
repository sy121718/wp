package presentationservice

import (
	"context"
	"slices"
	"strings"

	"go_wp/internal/builder/publish"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
)

var _ contenttemplatecontract.ImpactProvider = (*Service)(nil)

// ListTemplateImpactRefs 实现 contenttemplatecontract.ImpactProvider：
// 列出工程内全部实例（走 List 取应用模板快照并合并 override 后的文档），
// 返回绑定目标模板的实例主绑定及文档内结构槽位绑定。
func (s *Service) ListTemplateImpactRefs(ctx context.Context, projectID string,
	templateIDs []string) (refs []contenttemplatecontract.TemplateReference, unparsable int, err error) {
	projectID = strings.TrimSpace(projectID)
	if s == nil || projectID == "" || len(templateIDs) == 0 {
		return nil, 0, nil
	}
	known := make(map[string]struct{}, len(templateIDs))
	for _, id := range templateIDs {
		if id = strings.TrimSpace(id); id != "" {
			known[id] = struct{}{}
		}
	}
	if len(known) == 0 {
		return nil, 0, nil
	}
	list, err := s.List(ctx, &presentationdto.ListReq{ProjectID: projectID})
	if err != nil {
		return nil, 0, err
	}
	for _, inst := range list {
		if inst == nil {
			continue
		}
		if tid := strings.TrimSpace(inst.TemplateID); tid != "" {
			if _, ok := known[tid]; ok {
				refs = append(refs, contenttemplatecontract.TemplateReference{
					TemplateID: tid, Kind: contenttemplatecontract.ReferenceKindInstance,
					InstanceID: inst.ID, EntityType: inst.EntityType, EntityID: inst.EntityID,
					URLPath: inst.URLPath, RenderMode: inst.RenderMode,
				})
			}
		}
		if len(inst.Document) == 0 {
			continue
		}
		bindings, perr := pipeline.ParseStructureBindings(inst.Document)
		if perr != nil {
			unparsable++
			continue
		}
		slotsByTemplate := map[string][]string{}
		for slot, id := range bindings.TemplateBindings() {
			if _, ok := known[id]; ok {
				slotsByTemplate[id] = append(slotsByTemplate[id], slot)
			}
		}
		for id, slots := range slotsByTemplate {
			slices.Sort(slots)
			refs = append(refs, contenttemplatecontract.TemplateReference{
				TemplateID: id, Kind: contenttemplatecontract.ReferenceKindInstance, Slots: slots,
				InstanceID: inst.ID, EntityType: inst.EntityType, EntityID: inst.EntityID,
				URLPath: inst.URLPath, RenderMode: inst.RenderMode,
			})
		}
	}
	return refs, unparsable, nil
}
