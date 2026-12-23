package pageservice

import (
	"bytes"
	"context"
	json "go_wp/pkg/jsonx"
	"slices"
	"sort"
	"strings"

	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	"go_wp/pkg/builder"
	publish "go_wp/pkg/publish"
)

var (
	_ pagecontract.TemplateRefTxReader       = (*Service)(nil)
	_ contenttemplatecontract.ImpactProvider = (*Service)(nil)
)

// ListPageTemplateRefsTx 在调用方事务内反查页面草稿、历史版本与现行产物依赖。
func (s *Service) ListPageTemplateRefsTx(ctx context.Context, tx *gorm.DB, projectID string, templateIDs []string) ([]pagecontract.TemplateRef, error) {
	rows, err := s.model.ListTemplateRefRowsTx(ctx, tx, projectID, templateIDs)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(templateIDs))
	for _, id := range templateIDs {
		known[id] = true
	}
	out := make([]pagecontract.TemplateRef, 0, len(rows))
	for _, row := range rows {
		if row.FromDependency {
			// 依赖行只挂实际命中的单个模板 ID，不再广播到全部入参 templateIDs。
			tid := strings.TrimSpace(row.TemplateID)
			if tid == "" || !known[tid] {
				continue
			}
			out = append(out, pagecontract.TemplateRef{
				TemplateID: tid, PageID: row.PageID, Title: row.Title, Path: row.DraftPath,
			})
			continue
		}
		bindings, perr := pipeline.ParseStructureBindings(row.Document)
		if perr != nil {
			for _, id := range templateIDs {
				out = append(out, pagecontract.TemplateRef{
					TemplateID: id, PageID: row.PageID, Title: row.Title, Path: row.DraftPath,
				})
			}
			continue
		}
		slotsByTemplate := map[string][]string{}
		for slot, id := range bindings.TemplateBindings() {
			if known[id] {
				slotsByTemplate[id] = append(slotsByTemplate[id], slot)
			}
		}
		for id, slots := range slotsByTemplate {
			sort.Strings(slots)
			out = append(out, pagecontract.TemplateRef{
				TemplateID: id, PageID: row.PageID, Title: row.Title, Path: row.DraftPath, Slots: slots,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TemplateID != out[j].TemplateID {
			return out[i].TemplateID < out[j].TemplateID
		}
		return out[i].PageID < out[j].PageID
	})
	return out, nil
}

// ListTemplateImpactRefs 实现 contenttemplatecontract.ImpactProvider：
// 覆盖页面草稿的 structure 绑定（解析失败时按 id 子串兜底计入 unparsable）与现行产物依赖表，
// 保证未构建的绑定页面与草稿解绑但产物仍依赖的页面都不会遗漏。
func (s *Service) ListTemplateImpactRefs(ctx context.Context, projectID string,
	templateIDs []string) (refs []contenttemplatecontract.TemplateReference, unparsable int, err error) {
	projectID = strings.TrimSpace(projectID)
	if s == nil || projectID == "" || len(templateIDs) == 0 {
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

	drafts, err := s.ListDraftsByProject(ctx, projectID)
	if err != nil {
		return nil, 0, err
	}
	for i := range drafts {
		d := &drafts[i]
		title, slotsByTemplate, perr := parsePageDraftStructureBindings(d.DraftDocument)
		if perr != nil {
			unparsable++
			for _, id := range targetIDs {
				if bytes.Contains(d.DraftDocument, []byte(id)) {
					refs = append(refs, contenttemplatecontract.TemplateReference{
						TemplateID: id, Kind: contenttemplatecontract.ReferenceKindPage,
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
			refs = append(refs, contenttemplatecontract.TemplateReference{
				TemplateID: id, Kind: contenttemplatecontract.ReferenceKindPage, Slots: slots,
				PageID: d.ID, PagePath: d.DraftPath, PageTitle: title,
			})
		}
	}

	for _, id := range targetIDs {
		dep := publish.ContentTemplateKey(id)
		hit, derr := s.FindPagesByDependency(ctx, projectID, dep.Kind, dep.Key)
		if derr != nil {
			return nil, 0, derr
		}
		for i := range hit {
			refs = append(refs, contenttemplatecontract.TemplateReference{
				TemplateID: id, Kind: contenttemplatecontract.ReferenceKindPage,
				PageID: hit[i].ID, PageTitle: hit[i].Title,
			})
		}
	}
	return refs, unparsable, nil
}

func parsePageDraftStructureBindings(doc json.RawMessage) (title string,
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
