package contenttemplateservice

import (
	"cmp"
	"context"
	"slices"
	"strings"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
)

// impactSourcesReady 表示影响面反查是否可用；未登记任何提供方时调用方给「不可用」而不是空列表，
// 让界面区分「没人用」和「没能力查」。
func (s *Service) impactSourcesReady() bool {
	return s != nil && len(s.impactProviders) > 0
}

// listTemplateReferences 汇总已登记提供方反馈的模板引用事实，负责合并、去重与排序。
func (s *Service) listTemplateReferences(ctx context.Context, projectID string,
	templateIDs []string) (refs []contenttemplatedto.TemplateReference, unparsable int, err error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || len(templateIDs) == 0 {
		return nil, 0, nil
	}
	known := make(map[string]struct{}, len(templateIDs))
	targetIDs := make([]string, 0, len(templateIDs))
	for _, id := range templateIDs {
		if id = strings.TrimSpace(id); id != "" {
			if _, ok := known[id]; !ok {
				known[id] = struct{}{}
				targetIDs = append(targetIDs, id)
			}
		}
	}
	if len(targetIDs) == 0 {
		return nil, 0, nil
	}
	seen := map[string]struct{}{}
	add := func(ref contenttemplatedto.TemplateReference) {
		key := ref.Kind + "|" + ref.TemplateID + "|" + ref.PageID + ref.InstanceID
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		refs = append(refs, ref)
	}

	for _, provider := range s.impactProviders {
		if provider == nil {
			continue
		}
		partRefs, partUnparsable, perr := provider.ListTemplateImpactRefs(ctx, projectID, targetIDs)
		if perr != nil {
			return nil, 0, perr
		}
		unparsable += partUnparsable
		for _, ref := range partRefs {
			add(ref)
		}
	}

	slices.SortFunc(refs, func(a, b contenttemplatedto.TemplateReference) int {
		return cmp.Or(
			cmp.Compare(a.TemplateID, b.TemplateID),
			cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.PageID+a.InstanceID, b.PageID+b.InstanceID),
		)
	})
	return refs, unparsable, nil
}
