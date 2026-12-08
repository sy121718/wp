package l10nservice

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	l10ncontract "go_wp/internal/module/l10n/contract"
	"go_wp/pkg/l10n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
)

// EntityListItem 是翻译中心列表的一行：实体事实 + 目标语种完成度计数。
type EntityListItem struct {
	ID    string
	Title string
	Path  string

	Slots      int
	Missing    int
	Stale      int
	Synced     int
	DraftReady int
	DraftStale int
}

// ListInput 是列表查询：同步度与草稿状态是两个正交筛选。
type ListInput struct {
	ProjectID  string
	EntityType string
	Lang       string
	Keyword    string
	Page       int
	Limit      int

	// Sync 取值 missing / stale / synced；空表示不过滤。
	Sync string
	// Draft 取值 draft_ready / draft_stale；空表示不过滤。
	Draft string
}

// SlotView 是工作台里一个槽位的对照视图。
type SlotView struct {
	Path           string
	Kind           l10n.FieldKind
	Source         string
	Approved       string
	ApprovedSource string
	Version        int64

	Draft       string
	DraftStale  bool
	DraftEngine string
	// DraftSourceHash 是草稿对应的源文哈希（批量审核按它做乐观锁）。
	DraftSourceHash string

	Missing bool
	Stale   bool
	Synced  bool
}

// EntityDetail 是单个实体在目标语种下的全部槽位事实。
type EntityDetail struct {
	EntityType string
	EntityID   string
	Title      string
	Path       string
	Lang       string
	Slots      []SlotView
}

// ListEntities 列举实体并计算目标语种完成度。
//
// 完成度按真实槽位算：源文取 Provider 的主语言槽位，译文只读 sys_localization，
// 因此「从没翻译过的实体」也能出现在列表里。
func (s *Service) ListEntities(ctx context.Context, in ListInput) (pagination.Result[EntityListItem], error) {
	out := pagination.Result[EntityListItem]{}
	if s.directory == nil {
		return out, ErrUnknownEntityType
	}
	page, limit := normalizePage(in.Page, in.Limit)
	syncFilter := strings.TrimSpace(in.Sync)
	draftFilter := strings.TrimSpace(in.Draft)

	// 完成度依赖逐实体槽位，筛选在内存里做：先按页放大一档再过滤会让分页失真，
	// 所以这里要求「带筛选时按实体全量扫一页候选」——上限由目录实现自己裁定。
	query := l10ncontract.EntityQuery{Page: page, Limit: limit, Keyword: in.Keyword}
	if syncFilter != "" || draftFilter != "" {
		query.Page = 1
		query.Limit = limit * 5
	}
	res, err := s.directory.List(ctx, in.ProjectID, in.EntityType, query)
	if err != nil {
		return out, err
	}
	items, err := s.fillCompletion(ctx, in.ProjectID, in.EntityType, in.Lang, res.Items)
	if err != nil {
		return out, err
	}
	if syncFilter != "" || draftFilter != "" {
		items = filterCompletion(items, syncFilter, draftFilter)
		out.Items = items
		out.Total = int64(len(items))
		out.Page = 1
		out.Limit = limit
		return out, nil
	}
	out.Items = items
	out.Total = res.Total
	out.Page = res.Page
	out.Limit = res.Limit
	return out, nil
}

// EntityDetailOf 读取实体在目标语种下的槽位对照。
func (s *Service) EntityDetailOf(ctx context.Context, projectID, entityType, entityID, lang string) (EntityDetail, error) {
	detail := EntityDetail{EntityType: entityType, EntityID: entityID, Lang: lang}
	provider, err := s.providerOf(entityType)
	if err != nil {
		return detail, err
	}
	_, err = rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (EntityDetail, error) {
		if verr := provider.VerifyOwner(ctx, tx, projectID, entityID); verr != nil {
			return detail, verr
		}
		slots, serr := provider.Slots(ctx, tx, projectID, entityID)
		if serr != nil {
			return detail, serr
		}
		rows, rerr := s.model.Rows(ctx, tx, projectID, l10n.Query{
			EntityType: entityType, EntityIDs: []string{entityID}, Lang: lang,
		})
		if rerr != nil {
			return detail, rerr
		}
		byPath := make(map[string]l10n.Row, len(rows))
		for _, row := range rows {
			byPath[row.SlotPath] = row
		}
		views := make([]SlotView, 0, len(slots))
		for _, slot := range slots {
			views = append(views, slotView(slot, byPath[slot.Path]))
		}
		sort.Slice(views, func(i, j int) bool { return views[i].Path < views[j].Path })
		detail.Slots = views
		detail.Title, detail.Path = entityTitleAndPath(views)
		return detail, nil
	})
	if err != nil {
		return EntityDetail{}, err
	}
	return detail, nil
}

// entityTitleAndPath 用主语言原文给出实体的可读标题与路径。
//
// 翻译中心不该让编辑面对裸 UUID：标题优先取 title / name / subtitle 槽位原文，
// 页面这类实体没有标题字段，退到 route / path 槽位（页面机器名）再退到 slug；
// 两者都没有时留空，由调用方退回 id。
func entityTitleAndPath(slots []SlotView) (title, path string) {
	for _, want := range []string{"title", "name", "subtitle", "route", "path"} {
		for _, slot := range slots {
			if slot.Path == want && strings.TrimSpace(slot.Source) != "" {
				title = strings.TrimSpace(slot.Source)
				break
			}
		}
		if title != "" {
			break
		}
	}
	for _, want := range []string{"slug", "route", "path"} {
		for _, slot := range slots {
			if slot.Path != want {
				continue
			}
			slug := strings.Trim(strings.TrimSpace(slot.Source), "/")
			if slug != "" {
				path = "/" + slug
			}
			break
		}
		if path != "" {
			break
		}
	}
	return title, path
}

// ApplyTranslationMemory 把最匹配的已审译文写进草稿（不直接生效）。
func (s *Service) ApplyTranslationMemory(ctx context.Context, in DraftInput) (l10n.Row, error) {
	hit, err := s.bestMemory(ctx, in.ProjectID, in.EntityType, in.EntityID, in.SlotPath, in.Lang)
	if err != nil {
		return l10n.Row{}, err
	}
	in.Text = hit.Text
	in.Engine = l10n.EngineImport
	return s.SaveDraft(ctx, in)
}

// MemorySuggestion 是工作台展示的 TM 建议。
type MemorySuggestion struct {
	SourceText string
	Text       string
	ApprovedAt time.Time
}

// MemoryFor 读取槽位源文对应的翻译记忆建议。
func (s *Service) MemoryFor(ctx context.Context, projectID, entityType, entityID, slotPath, lang string) ([]MemorySuggestion, error) {
	provider, err := s.providerOf(entityType)
	if err != nil {
		return nil, err
	}
	var out []MemorySuggestion
	out, err = rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) ([]MemorySuggestion, error) {
		if verr := provider.VerifyOwner(ctx, tx, projectID, entityID); verr != nil {
			return nil, verr
		}
		slots, serr := provider.Slots(ctx, tx, projectID, entityID)
		if serr != nil {
			return nil, serr
		}
		var target *l10n.SourceSlot
		for i := range slots {
			if slots[i].Path == slotPath {
				target = &slots[i]
				break
			}
		}
		if target == nil {
			return nil, l10n.ErrInvalidKey
		}
		hash, herr := l10n.SourceHash(target.Text, target.Kind)
		if herr != nil {
			return nil, herr
		}
		hits, terr := s.model.Store().TranslationMemoryTx(ctx, tx, projectID, hash, lang, 5)
		if terr != nil {
			return nil, terr
		}
		for _, hit := range hits {
			out = append(out, MemorySuggestion{SourceText: hit.SourceText, Text: hit.Text, ApprovedAt: hit.ApprovedAt})
		}
		return out, nil
	})
	return out, err
}

func (s *Service) bestMemory(ctx context.Context, projectID, entityType, entityID, slotPath, lang string) (MemorySuggestion, error) {
	hits, err := s.MemoryFor(ctx, projectID, entityType, entityID, slotPath, lang)
	if err != nil {
		return MemorySuggestion{}, err
	}
	if len(hits) == 0 {
		return MemorySuggestion{}, errors.New("没有可套用的翻译记忆")
	}
	return hits[0], nil
}

func (s *Service) providerOf(entityType string) (l10n.Provider, error) {
	if s.registry == nil {
		return nil, ErrUnknownEntityType
	}
	provider, ok := s.registry.ProviderOf(entityType)
	if !ok {
		return nil, ErrUnknownEntityType
	}
	return provider, nil
}

func (s *Service) fillCompletion(ctx context.Context, projectID, entityType, lang string, items []l10ncontract.EntitySummary) ([]EntityListItem, error) {
	if len(items) == 0 {
		return nil, nil
	}
	provider, err := s.providerOf(entityType)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	rowsByEntity := map[string]map[string]l10n.Row{}
	slotsByEntity := map[string][]l10n.SourceSlot{}
	_, err = rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) ([]struct{}, error) {
		rows, rerr := s.model.Rows(ctx, tx, projectID, l10n.Query{
			EntityType: entityType, EntityIDs: ids, Lang: lang,
		})
		if rerr != nil {
			return nil, rerr
		}
		for _, row := range rows {
			if rowsByEntity[row.EntityID] == nil {
				rowsByEntity[row.EntityID] = map[string]l10n.Row{}
			}
			rowsByEntity[row.EntityID][row.SlotPath] = row
		}
		if batch, ok := provider.(l10n.BatchSlotProvider); ok {
			got, serr := batch.SlotsBatch(ctx, tx, projectID, ids)
			if serr != nil {
				return nil, serr
			}
			for _, id := range ids {
				slotsByEntity[id] = got[id]
			}
		} else {
			for _, id := range ids {
				slots, serr := provider.Slots(ctx, tx, projectID, id)
				if serr != nil {
					return nil, serr
				}
				slotsByEntity[id] = slots
			}
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]EntityListItem, 0, len(items))
	for _, item := range items {
		entry := EntityListItem{ID: item.ID, Title: item.Title, Path: item.Path}
		byPath := rowsByEntity[item.ID]
		for _, slot := range slotsByEntity[item.ID] {
			entry.Slots++
			view := slotView(slot, byPath[slot.Path])
			switch {
			case view.Missing:
				entry.Missing++
			case view.Stale:
				entry.Stale++
			default:
				entry.Synced++
			}
			if view.Draft != "" {
				if view.DraftStale {
					entry.DraftStale++
				} else {
					entry.DraftReady++
				}
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func slotView(slot l10n.SourceSlot, row l10n.Row) SlotView {
	view := SlotView{Path: slot.Path, Kind: slot.Kind, Source: slot.Text, Version: row.Version}
	current, herr := l10n.SourceHash(slot.Text, slot.Kind)
	if row.ApprovedText != nil && *row.ApprovedText != "" {
		view.Approved = *row.ApprovedText
		view.ApprovedSource = derefString(row.ApprovedSourceText)
		view.Synced = herr == nil && derefString(row.ApprovedSourceHash) == current
		view.Stale = !view.Synced
	} else {
		view.Missing = true
	}
	if row.DraftText != nil && *row.DraftText != "" {
		view.Draft = *row.DraftText
		view.DraftEngine = derefString(row.DraftEngine)
		view.DraftSourceHash = derefString(row.DraftSourceHash)
		view.DraftStale = herr != nil || derefString(row.DraftSourceHash) != current
	}
	return view
}

func filterCompletion(items []EntityListItem, syncFilter, draftFilter string) []EntityListItem {
	out := make([]EntityListItem, 0, len(items))
	for _, item := range items {
		if syncFilter != "" && !matchSync(item, syncFilter) {
			continue
		}
		if draftFilter == "draft_ready" && item.DraftReady == 0 {
			continue
		}
		if draftFilter == "draft_stale" && item.DraftStale == 0 {
			continue
		}
		out = append(out, item)
	}
	return out
}

func matchSync(item EntityListItem, want string) bool {
	switch want {
	case "missing":
		return item.Missing > 0
	case "stale":
		return item.Stale > 0
	case "synced":
		return item.Slots > 0 && item.Synced == item.Slots
	}
	return true
}

func normalizePage(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}
