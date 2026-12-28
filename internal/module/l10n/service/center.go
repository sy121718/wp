package l10nservice

import (
	"context"
	"sort"
	"strings"

	"gorm.io/gorm"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10ndto "go_wp/internal/module/l10n/dto"
	l10nenums "go_wp/internal/module/l10n/enums"
	"go_wp/pkg/l10n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
)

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
	siteID     string
	EntityType string
	EntityID   string
	EntityKind string
	Title      string
	Path       string
	Lang       string
	Slots      []SlotView
}

// ListEntities 列举实体并计算目标语种完成度。
//
// 完成度按真实槽位算：源文取 Provider 的主语言槽位，译文只读 sys_localization，
// 因此「从没翻译过的实体」也能出现在列表里。同步度与草稿状态是两个正交筛选，
// 取值为 missing / stale / synced 与 draft_ready / draft_stale，空表示不过滤。
func (s *Service) ListEntities(ctx context.Context, in l10ndto.ListReq) (pagination.Result[l10ndto.EntityRowView], error) {
	out := pagination.Result[l10ndto.EntityRowView]{}
	if s.directory == nil {
		return out, l10nenums.Err(l10nenums.ErrBadEntity)
	}
	page, limit := normalizePage(in.Page, in.Limit)
	syncFilters := normalizeSyncFilters(in.Sync, in.Syncs)
	draftFilter := strings.TrimSpace(in.Draft)

	// 完成度依赖逐实体槽位，筛选在内存里做：先按页放大一档再过滤会让分页失真，
	// 所以这里要求「带筛选时按实体全量扫一页候选」——上限由目录实现自己裁定。
	query := l10ncontract.EntityQuery{Page: page, Limit: limit, Keyword: in.Keyword}
	if len(syncFilters) > 0 || draftFilter != "" {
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
	if len(syncFilters) > 0 || draftFilter != "" {
		items = filterCompletion(items, syncFilters, draftFilter)
		paged, _ := pagination.Slice(items, page, limit)
		return pagination.NewResult(paged, int64(len(items)), page, limit), nil
	}
	return pagination.NewResult(items, res.Total, res.Page, res.Limit), nil
}

// EntityDetailOf 读取实体在目标语种下的槽位对照。
func (s *Service) EntityDetailOf(ctx context.Context, projectID, entityType, entityID, lang string) (EntityDetail, error) {
	return s.entityDetail(ctx, projectID, entityType, entityID, lang, nil)
}

// 编辑页需要整篇预译范围，其他调用只读取当前语种。
func (s *Service) entityDetail(ctx context.Context, projectID, entityType, entityID, lang string, editor *l10ndto.EditorFacts) (EntityDetail, error) {
	detail := EntityDetail{EntityType: entityType, EntityID: entityID, Lang: lang}
	provider, err := s.providerOf(entityType)
	if err != nil {
		return detail, err
	}
	_, err = rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (EntityDetail, error) {
		slots, siteID, serr := ownedSlots(ctx, tx, provider, projectID, entityID)
		detail.siteID = siteID
		if serr != nil {
			return detail, facingL10nErr(serr)
		}
		query := l10n.Query{EntityType: entityType, EntityIDs: []string{entityID}, Lang: lang}
		preview := editor != nil && len(editor.AITargetLangs) > 0 && s.translator != nil
		if preview {
			query.Lang = ""
		}
		rows, rerr := s.model.Rows(ctx, tx, projectID, query)
		if rerr != nil {
			return detail, rerr
		}
		if preview {
			setting, err := s.settings.GetTx(ctx, tx, projectID)
			if err != nil {
				return detail, err
			}
			plan, err := s.planAIDrafts(ctx, tx, projectID, entityType, entityID, slots, rows, EnqueueOptions{Langs: editor.AITargetLangs}, "", "")
			if err != nil {
				return detail, err
			}
			editor.AIReady = true
			s.prepareRoleChoices(editor, slots)
			editor.AIBatchLimit = setting.BatchLimit
			editor.AIEligible = plan.byLang[lang]
			editor.AIEligibleAll = plan.total
		}
		byPath := make(map[string]l10n.Row, len(rows))
		for _, row := range rows {
			if row.Lang == lang {
				byPath[row.SlotPath] = row
			}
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
	if entityType == l10n.EntityNavigation && s.directory != nil {
		detail.EntityKind = s.lookupNavigationKind(ctx, projectID, entityID, detail.Title)
	}
	return detail, nil
}

// lookupNavigationKind 从目录读出导航实体的 kind（navigation 目录把 kind 放在 Path 字段）。
func (s *Service) lookupNavigationKind(ctx context.Context, projectID, entityID, title string) string {
	const pageSize = 100
	search := func(keyword string) string {
		for page := 1; page <= 20; page++ {
			res, err := s.directory.List(ctx, projectID, l10n.EntityNavigation, l10ncontract.EntityQuery{
				Page: page, Limit: pageSize, Keyword: keyword,
			})
			if err != nil || len(res.Items) == 0 {
				return ""
			}
			for _, item := range res.Items {
				if item.ID == entityID {
					return strings.Trim(strings.TrimSpace(item.Path), "/")
				}
			}
			if int64(page*pageSize) >= res.Total {
				return ""
			}
		}
		return ""
	}
	if t := strings.TrimSpace(title); t != "" {
		if kind := search(t); kind != "" {
			return kind
		}
	}
	return search("")
}

// entityTitleAndPath 用主语言原文给出实体的可读标题与路径。
//
// 翻译中心不该让编辑面对裸 UUID：标题优先取 title / name / subtitle 槽位原文，
// 页面这类实体没有标题字段，退到 settings/seo/title（SEO 标题）、route / path
// （页面机器名）与 route/slug / slug（页面本地化路径片段）；都没有时留空，
// 由调用方退回 id。
func entityTitleAndPath(slots []SlotView) (title, path string) {
	for _, want := range []string{"title", "name", "subtitle", "settings/seo/title", "route", "path", "route/slug", "slug"} {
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
	for _, want := range []string{"slug", "route/slug", "route", "path"} {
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

// MemoryFor 读取槽位源文对应的翻译记忆建议。
func (s *Service) MemoryFor(ctx context.Context, projectID, entityType, entityID, slotPath, lang string) ([]l10ndto.Suggestion, error) {
	provider, err := s.providerOf(entityType)
	if err != nil {
		return nil, err
	}
	var out []l10ndto.Suggestion
	out, err = rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) ([]l10ndto.Suggestion, error) {
		if verr := provider.VerifyOwner(ctx, tx, projectID, entityID); verr != nil {
			return nil, facingL10nErr(verr)
		}
		slots, serr := provider.Slots(ctx, tx, projectID, entityID)
		if serr != nil {
			return nil, facingL10nErr(serr)
		}
		var target *l10n.SourceSlot
		for i := range slots {
			if slots[i].Path == slotPath {
				target = &slots[i]
				break
			}
		}
		if target == nil {
			return nil, l10nenums.Err(l10nenums.ErrInvalidParam)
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
			out = append(out, l10ndto.Suggestion{SourceText: hit.SourceText, Text: hit.Text, ApprovedAt: hit.ApprovedAt})
		}
		return out, nil
	})
	return out, err
}

// MemoryForSlots 批量读取一组槽位源文对应的翻译记忆建议，返回 slotPath → 建议列表。
func (s *Service) MemoryForSlots(ctx context.Context, projectID, lang string, slots []SlotView, limit int) (map[string][]l10ndto.Suggestion, error) {
	out := make(map[string][]l10ndto.Suggestion, len(slots))
	if len(slots) == 0 || strings.TrimSpace(lang) == "" {
		return out, nil
	}
	hashByPath := make(map[string]string, len(slots))
	hashes := make([]string, 0, len(slots))
	for _, slot := range slots {
		h, herr := l10n.SourceHash(slot.Source, slot.Kind)
		if herr != nil || strings.TrimSpace(h) == "" {
			continue
		}
		hashByPath[slot.Path] = h
		hashes = append(hashes, h)
	}
	if len(hashes) == 0 {
		return out, nil
	}
	byHash, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (map[string][]l10n.TMHit, error) {
		return s.model.Store().TranslationMemoryBatchTx(ctx, tx, projectID, hashes, lang, limit)
	})
	if err != nil {
		return nil, err
	}
	for path, h := range hashByPath {
		hits := byHash[h]
		if len(hits) == 0 {
			continue
		}
		sugs := make([]l10ndto.Suggestion, 0, len(hits))
		for _, hit := range hits {
			sugs = append(sugs, l10ndto.Suggestion{
				SourceText: hit.SourceText, Text: hit.Text, ApprovedAt: hit.ApprovedAt,
			})
		}
		out[path] = sugs
	}
	return out, nil
}

func (s *Service) bestMemory(ctx context.Context, projectID, entityType, entityID, slotPath, lang string) (l10ndto.Suggestion, error) {
	hits, err := s.MemoryFor(ctx, projectID, entityType, entityID, slotPath, lang)
	if err != nil {
		return l10ndto.Suggestion{}, err
	}
	if len(hits) == 0 {
		return l10ndto.Suggestion{}, l10nenums.Err(l10nenums.ErrNoMemory)
	}
	return hits[0], nil
}

func (s *Service) providerOf(entityType string) (l10n.Provider, error) {
	if s.registry == nil {
		return nil, l10nenums.Err(l10nenums.ErrBadEntity)
	}
	provider, ok := s.registry.ProviderOf(entityType)
	if !ok {
		return nil, l10nenums.Err(l10nenums.ErrBadEntity)
	}
	return provider, nil
}

func (s *Service) fillCompletion(ctx context.Context, projectID, entityType, lang string, items []l10ncontract.EntitySummary) ([]l10ndto.EntityRowView, error) {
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
				return nil, facingL10nErr(serr)
			}
			for _, id := range ids {
				slotsByEntity[id] = got[id]
			}
		} else {
			for _, id := range ids {
				slots, serr := provider.Slots(ctx, tx, projectID, id)
				if serr != nil {
					return nil, facingL10nErr(serr)
				}
				slotsByEntity[id] = slots
			}
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]l10ndto.EntityRowView, 0, len(items))
	for _, item := range items {
		entry := l10ndto.EntityRowView{ID: item.ID, Title: item.Title, Path: item.Path}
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

func filterCompletion(items []l10ndto.EntityRowView, syncFilters []string, draftFilter string) []l10ndto.EntityRowView {
	out := make([]l10ndto.EntityRowView, 0, len(items))
	for _, item := range items {
		if len(syncFilters) > 0 && !matchAnySync(item, syncFilters) {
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

func matchAnySync(item l10ndto.EntityRowView, wants []string) bool {
	for _, want := range wants {
		if matchSync(item, want) {
			return true
		}
	}
	return false
}

// normalizeSyncFilters 按逗号拆分 CSV 多值筛选（单个参数可含多个值），
// 与 utils.MergeTrimmed 的单位/多值切片语义不同，保留独立实现。
func normalizeSyncFilters(single string, many []string) []string {
	seen := make(map[string]struct{}, len(many)+1)
	out := make([]string, 0, len(many)+1)
	appendCSV := func(raw string) {
		for _, part := range strings.Split(raw, ",") {
			v := strings.TrimSpace(part)
			if v == "" {
				continue
			}
			if _, ok := seen[v]; ok {
				continue
			}
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	appendCSV(single)
	for _, v := range many {
		appendCSV(v)
	}
	return out
}

func matchSync(item l10ndto.EntityRowView, want string) bool {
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
	return pagination.NormalizePageParams(page, limit, 20, 100)
}
