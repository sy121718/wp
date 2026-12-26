package pageservice

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	pagedto "go_wp/internal/module/page/dto"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

// ValidateCandidate 严格校验候选页面文档与路径冲突，全程零数据库写入（P06）。
func (s *Service) ValidateCandidate(ctx context.Context, req *pagedto.ValidateCandidateReq) (*pagedto.ValidateCandidateResp, error) {
	if req == nil {
		return nil, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	issues := make([]pagedto.CandidateIssue, 0)
	draftPath := strings.TrimSpace(req.DraftPath)
	if draftPath == "" {
		issues = append(issues, pagedto.CandidateIssue{Field: "draftPath", Code: "PATH_REQUIRED", Message: "draftPath is required"})
	} else if !strings.HasPrefix(draftPath, "/") {
		issues = append(issues, pagedto.CandidateIssue{Field: "draftPath", Code: "PATH_INVALID", Message: "draftPath must start with /"})
	}

	if len(req.Document) == 0 {
		issues = append(issues, pagedto.CandidateIssue{Field: "document", Code: "DOC_REQUIRED", Message: "document is required"})
	} else {
		doc, err := builder.ParsePage(req.Document)
		if err != nil {
			issues = append(issues, pagedto.CandidateIssue{Field: "document", Code: "DOC_INVALID_JSON", Message: err.Error()})
		} else {
			rawDoc := string(req.Document)
			if strings.Contains(strings.ToLower(rawDoc), "<script") || strings.Contains(strings.ToLower(rawDoc), "javascript:") {
				issues = append(issues, pagedto.CandidateIssue{Field: "document", Code: "UNSAFE_SCRIPT", Message: "script tags or javascript: URLs are forbidden"})
			}
			var walk func(nodes []*core.Node)
			walk = func(nodes []*core.Node) {
				for _, n := range nodes {
					if n == nil {
						continue
					}
					if _, err := core.Lookup(n.Type); err != nil {
						issues = append(issues, pagedto.CandidateIssue{
							NodeID: n.ID, Field: "type", Code: "UNKNOWN_COMPONENT",
							Message: fmt.Sprintf("unknown component type: %s", n.Type),
						})
					}
					if len(n.Props) > 0 {
						var propsMap map[string]any
						if uerr := json.Unmarshal(n.Props, &propsMap); uerr == nil {
							for k, v := range propsMap {
								if s, ok := v.(string); ok {
									ls := strings.ToLower(s)
									if strings.Contains(ls, "<script") || strings.Contains(ls, "javascript:") {
										issues = append(issues, pagedto.CandidateIssue{
											NodeID: n.ID, Field: "props." + k, Code: "UNSAFE_PROP",
											Message: "unsafe script content in prop",
										})
									}
								}
							}
						}
					}
					walk(n.Children)
				}
			}
			walk(doc.Root)
		}
	}

	// 指定站点时，其他站点可以使用相同路径，冲突信息也不得包含其他站点的页面。
	if s != nil && draftPath != "" && strings.TrimSpace(req.ProjectID) != "" {
		projectID, siteID := strings.TrimSpace(req.ProjectID), strings.TrimSpace(req.SiteID)
		if siteID != "" && s.sites != nil {
			site, err := s.sites.GetSite(ctx, projectID, siteID)
			if err != nil {
				return nil, err
			}
			if site == nil || site.ProjectID != projectID || site.ID != siteID {
				return nil, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
			}
		}
		list, err := s.List(ctx, &pagedto.ListReq{ProjectID: projectID, SiteID: siteID})
		if err != nil {
			return nil, err
		}
		exclude := strings.TrimSpace(req.ExcludePageID)
		for _, p := range list {
			if p.ID != exclude && strings.EqualFold(strings.TrimSpace(p.DraftPath), draftPath) {
				issues = append(issues, pagedto.CandidateIssue{
					Field: "draftPath", Code: "DUPLICATE_PATH",
					Message: fmt.Sprintf("draftPath %s is already used by page %s", draftPath, p.ID),
				})
				break
			}
		}
	}

	return &pagedto.ValidateCandidateResp{
		Valid:  len(issues) == 0,
		Issues: issues,
	}, nil
}

// ApplySelectionCandidate 在浏览器未保存文档快照上仅应用选中节点变更，严格检查版本与编辑序号冲突（C01/C02/C03）。
// 仅返回合并后的候选文档，后台绝不直接写库（由画布编辑器走单次撤销栈与原自动保存队列）。
func (s *Service) ApplySelectionCandidate(ctx context.Context, req *pagedto.SelectionPatchReq) (*pagedto.SelectionPatchResp, error) {
	if req == nil || len(req.SnapshotDocument) == 0 {
		return nil, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	if req.CurrentLocalEditSeq != req.LocalEditSeq {
		return nil, facing.WithStatus(fmt.Errorf("%w: local edit seq changed (%d != %d)", ErrDraftVersionConflict, req.CurrentLocalEditSeq, req.LocalEditSeq), http.StatusConflict)
	}
	if s != nil && strings.TrimSpace(req.PageID) != "" {
		cur, err := s.Detail(ctx, &pagedto.DetailReq{ProjectID: strings.TrimSpace(req.ProjectID), ID: strings.TrimSpace(req.PageID)})
		if err != nil {
			return nil, err
		}
		if cur.DraftVersion != req.BaseDraftVersion {
			return nil, facing.WithStatus(fmt.Errorf("%w: remote draft version changed (%d != %d)", ErrDraftVersionConflict, cur.DraftVersion, req.BaseDraftVersion), http.StatusConflict)
		}
	}
	selected := make(map[string]bool, len(req.SelectedNodeIDs))
	for _, id := range req.SelectedNodeIDs {
		if t := strings.TrimSpace(id); t != "" {
			selected[t] = true
		}
	}
	for nodeID := range req.PatchNodes {
		if !selected[nodeID] {
			return nil, facing.WithStatus(fmt.Errorf("SELECTION_SCOPE_VIOLATION: node %s is outside selected range", nodeID), http.StatusForbidden)
		}
	}
	doc, err := builder.ParsePage(req.SnapshotDocument)
	if err != nil {
		return nil, facing.WithStatus(ErrInvalidDocument, http.StatusBadRequest)
	}
	changed := make([]string, 0, len(req.PatchNodes))
	var apply func(nodes []*core.Node)
	apply = func(nodes []*core.Node) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			if patch, ok := req.PatchNodes[n.ID]; ok {
				propsMap := map[string]any{}
				if len(n.Props) > 0 {
					_ = json.Unmarshal(n.Props, &propsMap)
				}
				for k, v := range patch {
					propsMap[k] = v
				}
				if encoded, merr := json.Marshal(propsMap); merr == nil {
					n.Props = encoded
				}
				changed = append(changed, n.ID)
			}
			apply(n.Children)
		}
	}
	apply(doc.Root)
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return &pagedto.SelectionPatchResp{
		PageID:           strings.TrimSpace(req.PageID),
		BaseDraftVersion: req.BaseDraftVersion,
		LocalEditSeq:     req.LocalEditSeq,
		ChangedNodeIDs:   changed,
		CandidateDoc:     raw,
		Persisted:        false,
	}, nil
}

// SafeRevertDraft 在恢复已保存的 AI 改动前校验远端版本，他人已改动则返 409 冲突（C04）。
func (s *Service) SafeRevertDraft(ctx context.Context, projectID, pageID string, expectedCurrentVersion int64, restorePath string, restoreDoc json.RawMessage) (*pagedto.PageResp, error) {
	if s == nil {
		return nil, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	cur, err := s.Detail(ctx, &pagedto.DetailReq{ProjectID: strings.TrimSpace(projectID), ID: strings.TrimSpace(pageID)})
	if err != nil {
		return nil, err
	}
	if cur.DraftVersion != expectedCurrentVersion {
		return nil, facing.WithStatus(fmt.Errorf("%w: cannot revert, draft changed by another edit (%d != %d)", ErrDraftVersionConflict, cur.DraftVersion, expectedCurrentVersion), http.StatusConflict)
	}
	return s.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID:              cur.ID,
		ExpectedVersion: expectedCurrentVersion,
		DraftPath:       restorePath,
		DraftDocument:   restoreDoc,
	})
}
