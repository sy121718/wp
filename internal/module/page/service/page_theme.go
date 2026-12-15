package pageservice

import (
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	blockcontract "go_wp/internal/module/block/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/logger"
)

func (s *Service) mergeActiveTheme(ctx context.Context, projectID string, doc json.RawMessage) (json.RawMessage, error) {
	return pipeline.MergeActiveThemeIntoDocument(ctx, s.project, projectID, doc)
}

func (s *Service) ActiveThemeID(ctx context.Context, projectID string) string {
	theme, err := s.project.GetActiveTheme(ctx, projectID)
	if err != nil || theme == nil {
		return ""
	}
	return theme.ID
}

func (s *Service) RefreshThemeForTheme(ctx context.Context, themeID string, theme json.RawMessage) error {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return err
	}
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		rows, err := s.model.ListThemePageSnapshots(ctx, projectID, themeID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			snapshot := json.RawMessage(`{}`)
			if merged := builder.MergeThemeRawJSON(theme, row.Override); len(merged) > 0 {
				snapshot = merged
			}

			snapshot = builder.InjectThemeID(snapshot, themeID)
			if err := s.model.UpdateThemeSnapshot(ctx, projectID, row.ID, snapshot); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) RefreshStructureForTheme(ctx context.Context, themeID string, structure json.RawMessage) error {
	var themeBindings builder.StructureBindings
	if len(structure) > 0 {
		if err := json.Unmarshal(structure, &themeBindings); err != nil {
			return err
		}
	}
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return err
	}
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		rows, err := s.model.ListThemePageStructureSnapshots(ctx, projectID, themeID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			pageBindings := builder.StructureBindings{}
			if len(row.Structure) > 0 {
				if err := json.Unmarshal(row.Structure, &pageBindings); err != nil {
					return err
				}
			}
			merged := pipeline.MergeStructureBindings(pageBindings, themeBindings)
			structureJSON, err := json.Marshal(merged)
			if err != nil {
				return err
			}
			if err := s.model.UpdateStructureSnapshot(ctx, projectID, row.ID, structureJSON); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) MarkStaleForTheme(ctx context.Context, themeID string) (ids []string, err error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	hit := &staleIDCollector{}
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		ids, merr := s.model.MarkStaleForTheme(ctx, projectID, themeID)
		if merr != nil {
			return nil, merr
		}
		hit.add(ids)
	}
	affected := hit.list()
	s.logStaleImpact(ctx, "theme:"+themeID, affected)
	return affected, nil
}

func (s *Service) MarkStaleForBlock(ctx context.Context, blockID string) (ids []string, err error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	blockIDs := s.blockDependencyClosure(ctx, blockID)
	hit := &staleIDCollector{}
	at := time.Now().UTC()
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		ids, merr := s.model.MarkStaleByBlockDependencies(ctx, projectID, blockIDs, at)
		if merr != nil {
			return nil, merr
		}
		hit.add(ids)
	}
	affected := hit.list()
	s.logStaleImpact(ctx, "block:"+blockID, affected)
	return affected, nil
}

// blockDependencyClosure 沿「块文档引用块」的关系递归扩展变更块闭包；
// 页面 page_dependencies 记录构建时实际命中的块集合（含结构模板内嵌块）。
func (s *Service) blockDependencyClosure(ctx context.Context, blockID string) []string {
	start := strings.TrimSpace(blockID)
	if start == "" {
		return nil
	}
	if s.blocks == nil {
		return []string{start}
	}
	seen := map[string]bool{start: true}
	queue := []string{start}
	out := []string{start}
	for len(queue) > 0 && len(out) < 256 {
		cur := queue[0]
		queue = queue[1:]
		refs, err := s.blocks.ListBlockSourceRefs(ctx, cur)
		if err != nil {
			logger.Scene("block").With("block_id", cur).Error(err, "递归反查块引用失败（使用已收集闭包）")
			break
		}
		for _, ref := range refs {
			if ref.Kind != blockcontract.UsageKindBlockDocument {
				continue
			}
			id := strings.TrimSpace(ref.EntityID)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			queue = append(queue, id)
			out = append(out, id)
		}
	}
	return out
}

func (s *Service) CountBlockReference(ctx context.Context, blockID string) (int64, error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		n, cerr := s.model.CountBlockReference(ctx, projectID, blockID)
		if cerr != nil {
			return 0, cerr
		}
		total += n
	}
	return total, nil
}

func (s *Service) ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]blockcontract.BlockUsage, 0, 2)
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		rows, rerr := s.model.ListBlockSourceRefs(ctx, projectID, blockID)
		if rerr != nil {
			return nil, rerr
		}
		for i := range rows {
			row := rows[i]
			label := strings.TrimSpace(row.Path)
			if label == "" {
				label = row.ID
			}

			if row.InDocument {
				out = append(out, blockcontract.BlockUsage{
					Kind: blockcontract.UsageKindPageDocument, ProjectID: projectID, EntityID: row.ID, Label: label,
				})
			}
			if row.InStructure {
				out = append(out, blockcontract.BlockUsage{
					Kind: blockcontract.UsageKindPageStructure, ProjectID: projectID, EntityID: row.ID,
					Label: label, Detail: "header/footer/slots",
				})
			}
		}

		revs, rerr := s.model.ListBlockRevisionRefs(ctx, projectID, blockID)
		if rerr != nil {
			return nil, rerr
		}
		for i := range revs {
			label := strings.TrimSpace(revs[i].Path)
			if label == "" {
				label = revs[i].PageID
			}
			out = append(out, blockcontract.BlockUsage{
				Kind: blockcontract.UsageKindPageRevision, ProjectID: projectID, EntityID: revs[i].PageID,
				Label: label, Detail: fmt.Sprintf("revision v%d", revs[i].Version),
			})
		}
	}
	return out, nil
}

func (s *Service) AttachThemeToUnassigned(ctx context.Context, projectID, themeID string) error {
	return s.model.AttachThemeToUnassigned(ctx, projectID, themeID)
}

func (s *Service) ReskinProjectForTheme(ctx context.Context, projectID, themeID string, theme, structure json.RawMessage) error {
	var themeBindings builder.StructureBindings
	if len(structure) > 0 {
		if err := json.Unmarshal(structure, &themeBindings); err != nil {
			return err
		}
	}
	return s.model.Transaction(ctx, func(tx *gorm.DB) error {
		if err := s.model.ReattachProjectPagesToThemeTx(ctx, tx, projectID, themeID); err != nil {
			return err
		}
		rows, err := s.model.ListThemePageSnapshotsTx(ctx, tx, projectID, themeID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, row := range rows {
			snapshot := json.RawMessage(`{}`)
			if merged := builder.MergeThemeRawJSON(theme, row.Override); len(merged) > 0 {
				snapshot = merged
			}

			snapshot = builder.InjectThemeID(snapshot, themeID)
			if err := s.model.UpdateThemeSnapshotTx(ctx, tx, projectID, row.ID, snapshot, now); err != nil {
				return err
			}
		}
		structRows, err := s.model.ListThemePageStructureSnapshotsTx(ctx, tx, projectID, themeID)
		if err != nil {
			return err
		}

		structureJSON, err := json.Marshal(themeBindings)
		if err != nil {
			return err
		}
		for _, row := range structRows {
			if err := s.model.UpdateStructureSnapshotTx(ctx, tx, projectID, row.ID, structureJSON, now); err != nil {
				return err
			}
		}
		return s.model.MarkStaleForThemeTx(ctx, tx, projectID, themeID, now)
	})
}

func (s *Service) pageContextOf(ctx context.Context, pageID, lang string) (projectID, logicalPath string) {
	return s.pageContextOfWithDefault(ctx, pageID, lang, "")
}

func (s *Service) pageContextOfWithDefault(ctx context.Context, pageID, lang, defaultLang string) (projectID, logicalPath string) {
	if strings.TrimSpace(pageID) == "" {
		return "", ""
	}

	page, err := s.locatePageInProjects(ctx, pageID)
	if err != nil || page == nil {
		return "", ""
	}
	logicalPath = page.DraftPath
	if pub, perr := s.model.GetPublication(ctx, pageID, buildLang(lang)); perr == nil && pub != nil && pub.ActivePath != "" {
		rule := s.langURLRuleOf(ctx, page.ProjectID)
		if dl := strings.TrimSpace(defaultLang); dl != "" {
			rule = pipeline.LangURLRuleForProjectWithDefault(ctx, s.project, page.ProjectID, dl)
		}
		logicalPath = rule.Strip(buildLang(lang), pub.ActivePath)
	}
	return page.ProjectID, logicalPath
}
