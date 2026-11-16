package contenttemplateservice

import (
	"bytes"
	"cmp"
	"context"
	json "go_wp/pkg/jsonx"
	"slices"
	"strings"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	"go_wp/pkg/builder"
	publish "go_wp/pkg/publish"
)

// SetImpactSources 注入影响面反查需要的两个跨模块读口：页面草稿与自动发布实例。
//
// 只给读口不给整服务：模板模块只回答「谁引用了这个模板」，
// 不判断页面是否要重建、实例是否需要重新发布。
func (s *Service) SetImpactSources(pages pagecontract.PageService,
	instances presentationcontract.TemplateImpactReader) {
	if s == nil {
		return
	}
	s.impactPages = pages
	s.impactInstances = instances
}

// impactSourcesReady 表示影响面反查是否可用；两个源都没有时调用方给「不可用」而不是空列表，
// 让界面区分「没人用」和「没能力查」。
func (s *Service) impactSourcesReady() bool {
	return s != nil && (s.impactPages != nil || s.impactInstances != nil)
}

// listTemplateReferences 汇总一个工程里仍引用给定模板的事实。
//
// 三个来源都要覆盖：页面草稿的 structure 绑定、页面已构建产物声明的依赖、
// 自动发布实例的模板绑定与实例文档绑定。只扫草稿会漏掉「草稿解绑但线上产物仍在跑」
// 的页面；只有文档解析失败时才退化为按 id 子串兜底，并把条数计入 unparsable 交界面提示。
func (s *Service) listTemplateReferences(ctx context.Context, projectID string,
	templateIDs []string) (refs []contenttemplatedto.TemplateReference, unparsable int, err error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || len(templateIDs) == 0 {
		return nil, 0, nil
	}
	known := make(map[string]struct{}, len(templateIDs))
	for _, id := range templateIDs {
		if id = strings.TrimSpace(id); id != "" {
			known[id] = struct{}{}
		}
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

	if s.impactPages != nil {
		drafts, derr := s.impactPages.ListDrafts(ctx)
		if derr != nil {
			return nil, 0, derr
		}
		for i := range drafts {
			d := &drafts[i]
			if strings.TrimSpace(d.ProjectID) != projectID {
				continue
			}
			title, slotsByTemplate, perr := structureBindingsInDocument(d.DraftDocument)
			if perr != nil {
				unparsable++

				for id := range known {
					if bytes.Contains(d.DraftDocument, []byte(id)) {
						add(contenttemplatedto.TemplateReference{
							TemplateID: id, Kind: contenttemplatedto.ReferenceKindPage,
							PageID: d.ID, PagePath: d.DraftPath,
						})
					}
				}
				continue
			}
			for id, slots := range slotsByTemplate {
				if _, ok := known[id]; !ok {
					continue
				}
				add(contenttemplatedto.TemplateReference{
					TemplateID: id, Kind: contenttemplatedto.ReferenceKindPage, Slots: slots,
					PageID: d.ID, PagePath: d.DraftPath, PageTitle: title,
				})
			}
		}
	}

	if s.impactInstances != nil {
		list, lerr := s.impactInstances.ListTemplateImpactInstances(ctx, projectID)
		if lerr != nil {
			return nil, 0, lerr
		}
		for _, inst := range list {
			if tid := strings.TrimSpace(inst.TemplateID); tid != "" {
				if _, ok := known[tid]; ok {
					add(contenttemplatedto.TemplateReference{
						TemplateID: tid, Kind: contenttemplatedto.ReferenceKindInstance,
						InstanceID: inst.ID, EntityType: inst.EntityType, EntityID: inst.EntityID,
						URLPath: inst.URLPath, RenderMode: inst.RenderMode,
					})
				}
			}
			if len(inst.Document) == 0 {
				continue
			}
			_, slotsByTemplate, perr := structureBindingsInDocument(inst.Document)
			if perr != nil {
				unparsable++
				continue
			}
			for id, slots := range slotsByTemplate {
				if _, ok := known[id]; !ok {
					continue
				}
				add(contenttemplatedto.TemplateReference{
					TemplateID: id, Kind: contenttemplatedto.ReferenceKindInstance, Slots: slots,
					InstanceID: inst.ID, EntityType: inst.EntityType, EntityID: inst.EntityID,
					URLPath: inst.URLPath, RenderMode: inst.RenderMode,
				})
			}
		}
	}

	if s.impactPages != nil {
		for id := range known {
			dep := publish.ContentTemplateKey(id)
			hit, derr := s.impactPages.FindPagesByDependency(ctx, projectID, dep.Kind, dep.Key)
			if derr != nil {
				return nil, 0, derr
			}
			for i := range hit {
				add(contenttemplatedto.TemplateReference{
					TemplateID: id, Kind: contenttemplatedto.ReferenceKindPage,
					PageID: hit[i].ID, PageTitle: hit[i].Title,
				})
			}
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

// structureBindingsInDocument 从页面 / 实例文档里读结构模板槽位绑定与 SEO 标题。
func structureBindingsInDocument(doc json.RawMessage) (title string,
	slotsByTemplate map[string][]string, err error) {
	if len(doc) == 0 {
		return "", nil, nil
	}
	var parsed struct {
		Settings struct {
			Structure builder.StructureBindings `json:"structure"`
			SEO       struct {
				Title string `json:"title"`
			} `json:"seo"`
		} `json:"settings"`
	}
	if jerr := json.Unmarshal(doc, &parsed); jerr != nil {
		return "", nil, jerr
	}
	for slot, id := range parsed.Settings.Structure.TemplateBindings() {
		if slotsByTemplate == nil {
			slotsByTemplate = map[string][]string{}
		}
		slotsByTemplate[id] = append(slotsByTemplate[id], slot)
	}
	for id := range slotsByTemplate {
		slices.Sort(slotsByTemplate[id])
	}
	return strings.TrimSpace(parsed.Settings.SEO.Title), slotsByTemplate, nil
}
