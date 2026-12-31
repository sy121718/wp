package pageservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	ct "go_wp/internal/module/contenttemplate/contract"
	pagecontract "go_wp/internal/module/page/contract"
	dto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	model "go_wp/internal/module/page/model"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/designreset"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

type resetDraft struct {
	ID, Name string
	Version  int64
	Document json.RawMessage
}
type resetBackup struct {
	Before resetDraft
	After  string
}
type resetPlan struct {
	drafts []resetDraft
	backup []resetBackup
	result dto.DesignResult
}

// DesignReset 的工程只从受控主题读取。站点外观是独立副本，接管不偷偷切换站点主题。
func (s *Service) DesignReset(ctx context.Context, r *dto.DesignResetReq) (any, error) {
	if r == nil || s.project == nil || s.sites == nil || s.designDrafts == nil || uuid.Validate(r.ThemeID) != nil {
		return nil, ErrInvalidParam
	}
	t, err := s.project.GetTheme(ctx, r.ThemeID)
	if err != nil {
		return nil, err
	}
	if t == nil || t.ID != r.ThemeID {
		return nil, ErrInvalidParam
	}
	project := t.ProjectID
	if err = s.requireProject(ctx, project); err != nil {
		return nil, err
	}
	switch r.Action {
	case "catalog":
		return s.designCatalog(ctx, project, t.ID)
	case "restore":
		return s.restoreDesign(ctx, project, r)
	case "preview", "apply":
	default:
		return nil, ErrInvalidParam
	}
	opt := designreset.Options{Mode: r.Mode, Groups: r.Groups, ImportedOnly: r.ImportedOnly}
	if r.Component != "" {
		opt.ComponentTypes = []string{r.Component}
	}
	if designreset.Validate(opt) != nil || len(r.Groups) == 0 {
		return nil, ErrInvalidParam
	}
	var rows []resetDraft
	var appearance json.RawMessage
	var siteID *string
	switch r.Scope {
	case "site", "page", "kind":
		if uuid.Validate(r.SiteID) != nil || (r.Scope == "site" && r.Target != "") || (r.Scope == "page" && uuid.Validate(r.Target) != nil) || (r.Scope == "kind" && !slices.Contains(pageenums.PageKinds(), r.Target)) {
			return nil, ErrInvalidParam
		}
		site, e := s.draftSite(ctx, project, r.SiteID)
		if e != nil {
			return nil, e
		}
		if site.ID != r.SiteID || site.ProjectID != project {
			return nil, ErrInvalidParam
		}
		siteID = &site.ID
		appearance = site.Appearance
		pages, e := s.model.SiteDrafts(ctx, project, site.ID)
		if e != nil {
			return nil, e
		}
		for _, p := range pages {
			if r.Scope == "page" && p.ID != r.Target || r.Scope == "kind" && p.Kind != r.Target {
				continue
			}
			rows = append(rows, resetDraft{p.ID, p.DraftPath, p.DraftVersion, p.DraftDocument})
		}
	case "template", "header", "footer":
		if r.SiteID != "" || uuid.Validate(r.Target) != nil {
			return nil, ErrInvalidParam
		}
		list, e := s.designDrafts.List(ctx, &ct.ListReq{ProjectID: project, IDs: []string{r.Target}})
		if e != nil {
			return nil, e
		}
		if len(list) != 1 || list[0].ProjectID != project || list[0].ID != r.Target || (r.Scope != "template" && list[0].EntityType != r.Scope) {
			return nil, ErrInvalidParam
		}
		v := list[0]
		rows = []resetDraft{{v.ID, v.Name, v.DraftVersion, v.DraftDocument}}
	default:
		return nil, ErrInvalidParam
	}
	if len(rows) == 0 {
		return nil, ErrInvalidParam
	}
	plan, err := planDesign(rows, opt)
	if err != nil {
		return nil, err
	}
	params := *r
	params.Action = ""
	params.Digest = ""
	payload, err := json.Marshal([]any{params, project, appearance, plan.backup})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(payload)
	plan.result.Digest = hex.EncodeToString(sum[:])
	if r.Action == "preview" {
		if siteID != nil && len(plan.drafts) > 0 {
			site, e := s.draftSite(ctx, project, *siteID)
			if e != nil {
				return nil, e
			}
			sample := plan.drafts[0]
			html, e := s.renderPreview(pagecontract.WithPreviewPageID(ctx, sample.ID), sample.Document, project, site, sample.Name, sample.ID, site.DefaultLang, builder.WithInertPreview())
			if e != nil {
				return nil, e
			}
			plan.result.Preview = string(html)
			plan.result.PreviewName = sample.Name
		}
		return &plan.result, nil
	}
	if r.Digest != plan.result.Digest || len(plan.drafts) == 0 {
		return nil, ErrDraftVersionConflict
	}
	snapshot, err := json.Marshal(plan.backup)
	if err != nil {
		return nil, err
	}
	record := &model.DesignReset{ID: uuid.NewString(), ProjectID: project, ThemeID: r.ThemeID, SiteID: siteID, Scope: r.Scope, Affected: len(plan.drafts), CreatedAt: time.Now().UTC(), Snapshot: snapshot}
	switch r.Scope {
	case "kind":
		record.TargetName = r.Target
	case "page", "header", "footer", "template":
		record.TargetName = plan.drafts[0].Name
	}
	err = s.model.TransactionScoped(ctx, project, func(tx *gorm.DB) error {
		if e := rls.LockProjectContentWrite(ctx, tx, project); e != nil {
			return e
		}
		return s.writeDesignTx(ctx, tx, record, plan.drafts, plan.backup)
	})
	if err != nil {
		return nil, mapPersistenceError(err)
	}
	plan.result.Snapshot = record.ID
	return &plan.result, nil
}

func planDesign(rows []resetDraft, opt designreset.Options) (*resetPlan, error) {
	plan := new(resetPlan)
	for _, row := range rows {
		raw, report, err := designreset.Apply(row.Document, opt)
		if err != nil {
			return nil, ErrInvalidDocument
		}
		result := &plan.result
		result.Protected += report.Protected
		result.Unknown += report.Unknown
		if report.Changed == 0 {
			continue
		}
		parsed, err := builder.ParsePage(raw)
		if err != nil {
			return nil, ErrInvalidDocument
		}
		if _, err = builder.ValidatePageTolerant(parsed); err != nil {
			return nil, ErrInvalidDocument
		}
		raw, err = json.Marshal(parsed)
		if err != nil {
			return nil, err
		}
		after, err := builder.DocumentDigest(raw)
		if err != nil {
			return nil, err
		}
		plan.backup = append(plan.backup, resetBackup{row, after})
		row.Document = raw
		plan.drafts = append(plan.drafts, row)
		result.Affected++
		result.Changed += report.Changed
		result.Components += report.Components
		item := dto.DesignChange{Name: row.Name}
		for _, change := range report.Changes {
			item.Paths = append(item.Paths, change.NodeID+" · "+change.Path+" ("+change.Source+")")
		}
		result.Documents = append(result.Documents, item)
	}
	return plan, nil
}

func (s *Service) designCatalog(ctx context.Context, project, theme string) (*dto.DesignCatalog, error) {
	sites, err := s.sites.ListSites(ctx, project)
	if err != nil {
		return nil, err
	}
	pages, err := s.model.ListPageTitles(ctx, project, "")
	if err != nil {
		return nil, err
	}
	templates, err := s.designDrafts.List(ctx, &ct.ListReq{ProjectID: project})
	if err != nil {
		return nil, err
	}
	history, err := s.model.ResetHistory(ctx, project, theme)
	if err != nil {
		return nil, err
	}
	out := new(dto.DesignCatalog)
	for _, v := range sites {
		if v.ProjectID == project {
			out.Sites = append(out.Sites, dto.DesignTarget{ID: v.ID, Name: v.Name})
		}
	}
	for _, v := range pages {
		out.Pages = append(out.Pages, dto.DesignTarget{ID: v.ID, Name: v.DraftPath, SiteID: v.SiteID, Kind: v.Kind})
	}
	for _, v := range templates {
		if v.ProjectID == project {
			out.Templates = append(out.Templates, dto.DesignTarget{ID: v.ID, Name: v.Name, Kind: v.EntityType})
		}
	}
	for _, v := range history {
		out.History = append(out.History, dto.DesignHistory{ID: v.ID, TargetName: v.TargetName, Scope: v.Scope, SiteID: v.SiteID, Affected: v.Affected, Created: v.CreatedAt.UnixMilli(), Restored: v.RestoredAt != nil})
	}
	return out, nil
}

func (s *Service) restoreDesign(ctx context.Context, project string, r *dto.DesignResetReq) (*dto.DesignResult, error) {
	if uuid.Validate(r.Snapshot) != nil {
		return nil, ErrInvalidParam
	}
	err := s.model.TransactionScoped(ctx, project, func(tx *gorm.DB) error {
		if e := rls.LockProjectContentWrite(ctx, tx, project); e != nil {
			return e
		}
		record, e := s.model.LockResetTx(ctx, tx, project, r.ThemeID, r.Snapshot)
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return ErrInvalidParam
		}
		if e != nil {
			return e
		}
		if record.RestoredAt != nil {
			return ErrDraftVersionConflict
		}
		var backup []resetBackup
		if e = json.Unmarshal(record.Snapshot, &backup); e != nil {
			return e
		}
		if len(backup) == 0 || len(backup) != record.Affected {
			return ErrInvalidDocument
		}
		drafts := make([]resetDraft, len(backup))
		for i, b := range backup {
			drafts[i] = b.Before
			drafts[i].Version++
		}
		now := time.Now().UTC()
		record.RestoredAt = &now
		return s.writeDesignTx(ctx, tx, record, drafts, backup)
	})
	if err != nil {
		return nil, mapPersistenceError(err)
	}
	return &dto.DesignResult{Snapshot: r.Snapshot}, nil
}

func (s *Service) writeDesignTx(ctx context.Context, tx *gorm.DB, r *model.DesignReset, drafts []resetDraft, backup []resetBackup) error {
	ids := make([]string, len(drafts))
	for i, d := range drafts {
		ids[i] = d.ID
	}
	locked := map[string]resetDraft{}
	if r.SiteID != nil {
		rows, e := s.model.LockSiteDesignTx(ctx, tx, r.ProjectID, *r.SiteID, ids)
		if e != nil {
			return e
		}
		for _, p := range rows {
			locked[p.ID] = resetDraft{p.ID, p.DraftPath, p.DraftVersion, p.DraftDocument}
		}
	} else {
		rows, e := s.designDrafts.LockDraftsTx(ctx, tx, r.ProjectID, ids)
		if e != nil {
			return e
		}
		for _, p := range rows {
			locked[p.ID] = resetDraft{p.ID, "", p.Version, p.Document}
		}
	}
	for i, d := range drafts {
		current, ok := locked[d.ID]
		if !ok || current.Version != d.Version || r.SiteID != nil && current.Name != d.Name {
			return ErrDraftVersionConflict
		}
		got, err := builder.DocumentDigest(current.Document)
		if err != nil {
			return err
		}
		want := backup[i].After
		if r.RestoredAt == nil {
			want, err = builder.DocumentDigest(backup[i].Before.Document)
			if err != nil {
				return err
			}
		}
		if got != want {
			return ErrDraftVersionConflict
		}
	}
	for _, d := range drafts {
		if r.SiteID == nil {
			if err := s.designDrafts.SaveDraftDocumentTx(ctx, tx, r.ProjectID, d.ID, d.Version, d.Document); err != nil {
				return err
			}
			continue
		}
		now := time.Now().UTC()
		rev := &model.RevisionEntity{ID: uuid.NewString(), PageID: d.ID, Version: d.Version + 1, DraftPath: d.Name, DraftDocument: d.Document, SourceHash: hash(d.Document), CreatedAt: now}
		if err := s.model.SaveDraftWithRevisionTx(ctx, tx, r.ProjectID, d.ID, d.Version, d.Name, d.Document, d.Version+1, now, rev); err != nil {
			return err
		}
	}
	return s.model.SaveResetTx(ctx, tx, r)
}
