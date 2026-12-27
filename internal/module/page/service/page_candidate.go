package pageservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

// ValidateCandidate 返回可定位的草稿错误。草稿允许安全的未完成节点，发布另有严格校验。
func (s *Service) ValidateCandidate(ctx context.Context, req *pagedto.ValidateCandidateReq) (*pagedto.ValidateCandidateResp, error) {
	if s == nil || req == nil {
		return nil, ErrInvalidParam
	}
	if err := s.requireProject(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	site, err := s.draftSite(ctx, req.ProjectID, req.SiteID)
	if err != nil {
		return nil, err
	}
	exclude := strings.TrimSpace(req.ExcludePageID)
	if exclude != "" && uuid.Validate(exclude) != nil {
		return nil, ErrInvalidParam
	}
	issues := make([]pagedto.CandidateIssue, 0)
	path, err := normalizePagePath(req.DraftPath)
	if req.DraftPath == "" {
		issues = append(issues, pagedto.CandidateIssue{Field: "draftPath", Code: "PATH_REQUIRED", Message: "draftPath is required"})
	} else if err != nil {
		issues = append(issues, pagedto.CandidateIssue{Field: "draftPath", Code: "PATH_INVALID", Message: "invalid or reserved draft path"})
	}
	if len(req.Document) == 0 {
		issues = append(issues, pagedto.CandidateIssue{Field: "document", Code: "DOC_REQUIRED", Message: "document is required"})
	} else if doc, err := builder.ParsePage(req.Document); err != nil {
		issues = append(issues, pagedto.CandidateIssue{Field: "document", Code: "DOC_INVALID_JSON", Message: "invalid document"})
	} else {
		issues = append(issues, candidateSafetyIssues(req.Document, doc)...)
		if _, err := builder.ValidatePageTolerant(doc); err != nil {
			issue := pagedto.CandidateIssue{Field: "document", Code: "DOC_INVALID", Message: "document fails draft validation"}
			var node *builder.NodeInvalidError
			if errors.As(err, &node) {
				issue.NodeID = node.NodeID
				if node.Field != "" {
					issue.Field = node.Field
				}
				if node.Expected != "" {
					issue.Message = node.Expected
				}
			}
			issues = append(issues, issue)
		}
	}
	if len(issues) == 0 {
		checkDoc, err := pipeline.MergeAppearanceIntoDocument(req.Document, site.Appearance)
		if err != nil {
			return nil, err
		}
		if err = s.checkDraftAvailability(ctx, req.ProjectID, site.ID, path, exclude, checkDoc); errors.Is(err, ErrPathOccupied) {
			issues = append(issues, pagedto.CandidateIssue{Field: "draftPath", Code: "DUPLICATE_PATH", Message: "draft path is already in use on this site"})
		} else if err != nil {
			return nil, err
		}
	}
	return &pagedto.ValidateCandidateResp{Valid: len(issues) == 0, Issues: issues}, nil
}

func candidateSafetyIssues(raw json.RawMessage, doc *builder.Page) []pagedto.CandidateIssue {
	var issues []pagedto.CandidateIssue
	rawDoc := string(raw)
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
	return issues
}

// checkDraftAvailability 是预演时的一次性只读检查。保存时仍在写事务中锁定模板并保留路径。
func (s *Service) checkDraftAvailability(ctx context.Context, projectID, siteID, path, exclude string, checkDoc json.RawMessage) error {
	var routes []string
	if s.routes != nil {
		var err error
		routes, err = s.siteRoutePaths(ctx, projectID, path)
		if err != nil {
			return ErrInvalidPath
		}
	}
	ids := templateIDsInPageDocument(checkDoc)
	return s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		occupied, err := s.model.CandidatePathOccupiedTx(tx, projectID, siteID, path, exclude, routes)
		if err != nil {
			return err
		}
		if occupied {
			return ErrPathOccupied
		}
		return s.checkPageTemplateRefsTx(ctx, tx, projectID, ids)
	})
}

func (s *Service) PreviewCreate(ctx context.Context, req *pagedto.CreateReq) (*pagedto.DraftPreviewResp, error) {
	page, checkDoc, err := s.prepareCreate(ctx, req)
	if err != nil {
		return nil, err
	}
	return s.previewDraft(ctx, page, checkDoc, 0)
}

func (s *Service) PreviewPatch(ctx context.Context, id string, req *pagedto.OpenAPIPagePatchReq) (*pagedto.DraftPreviewResp, error) {
	if req == nil || uuid.Validate(id) != nil {
		return nil, ErrInvalidParam
	}
	if err := s.requireProject(ctx, req.ProjectID); err != nil {
		return nil, err
	}
	page, err := s.model.GetByID(ctx, id, req.ProjectID)
	if err != nil {
		return nil, mapPersistenceError(err)
	}
	if page.DraftVersion != req.ExpectedVersion {
		return nil, ErrDraftVersionConflict
	}
	page.DraftPath, page.DraftDocument, err = validateDraft(req.DraftPath, req.DraftDocument)
	if err != nil {
		return nil, err
	}
	site, err := s.draftSite(ctx, page.ProjectID, page.SiteID)
	if err != nil {
		return nil, err
	}
	checkDoc, err := pipeline.MergeAppearanceIntoDocument(page.DraftDocument, site.Appearance)
	if err != nil {
		return nil, err
	}
	return s.previewDraft(ctx, page, checkDoc, req.ExpectedVersion)
}

func (s *Service) previewDraft(ctx context.Context, page *pagemodel.PageEntity, checkDoc json.RawMessage, version int64) (*pagedto.DraftPreviewResp, error) {
	doc, err := builder.ParsePage(page.DraftDocument)
	if err != nil || len(candidateSafetyIssues(page.DraftDocument, doc)) > 0 {
		return nil, ErrInvalidDocument
	}
	if err := s.checkDraftAvailability(ctx, page.ProjectID, page.SiteID, page.DraftPath, page.ID, checkDoc); err != nil {
		return nil, err
	}
	summary := fmt.Sprintf("Would create draft %s (%s)", page.DraftPath, page.Kind)
	if version > 0 {
		summary = fmt.Sprintf("Would update draft %s at v%d", page.DraftPath, version)
	}
	return &pagedto.DraftPreviewResp{DryRun: true, Summary: summary, WouldAffectCount: 1, DiffPreview: pagedto.DraftPreviewDiff{
		Valid: true, ProjectID: page.ProjectID, SiteID: page.SiteID, ID: page.ID, Kind: page.Kind, DraftPath: page.DraftPath, ExpectedVersion: version,
	}}, nil
}

// ApplySelectionCandidate 在浏览器未保存文档快照上仅应用选中节点变更，严格检查版本与编辑序号冲突（C01/C02/C03）。
// 仅返回合并后的候选文档，后台绝不直接写库（由画布编辑器走单次撤销栈与原自动保存队列）。
func (s *Service) ApplySelectionCandidate(ctx context.Context, req *pagedto.SelectionPatchReq) (*pagedto.SelectionPatchResp, error) {
	if req == nil || len(req.SnapshotDocument) == 0 {
		return nil, ErrInvalidParam
	}
	if req.CurrentLocalEditSeq != req.LocalEditSeq {
		return nil, fmt.Errorf("%w: local edit seq changed (%d != %d)", ErrDraftVersionConflict, req.CurrentLocalEditSeq, req.LocalEditSeq)
	}
	if s != nil && strings.TrimSpace(req.PageID) != "" {
		cur, err := s.Detail(ctx, &pagedto.DetailReq{ProjectID: strings.TrimSpace(req.ProjectID), ID: strings.TrimSpace(req.PageID)})
		if err != nil {
			return nil, err
		}
		if cur.DraftVersion != req.BaseDraftVersion {
			return nil, fmt.Errorf("%w: remote draft version changed (%d != %d)", ErrDraftVersionConflict, cur.DraftVersion, req.BaseDraftVersion)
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
		return nil, ErrInvalidDocument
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
		return nil, ErrInvalidParam
	}
	cur, err := s.Detail(ctx, &pagedto.DetailReq{ProjectID: strings.TrimSpace(projectID), ID: strings.TrimSpace(pageID)})
	if err != nil {
		return nil, err
	}
	if cur.DraftVersion != expectedCurrentVersion {
		return nil, fmt.Errorf("%w: cannot revert, draft changed by another edit (%d != %d)", ErrDraftVersionConflict, cur.DraftVersion, expectedCurrentVersion)
	}
	return s.SaveDraft(ctx, &pagedto.SaveDraftReq{
		ID:              cur.ID,
		ExpectedVersion: expectedCurrentVersion,
		DraftPath:       restorePath,
		DraftDocument:   restoreDoc,
	})
}
