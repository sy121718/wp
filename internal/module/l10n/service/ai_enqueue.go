package l10nservice

import (
	"context"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nenums "go_wp/internal/module/l10n/enums"
	l10nmodel "go_wp/internal/module/l10n/model"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
)

// EnqueueOptions 控制一次派发范围。
type EnqueueOptions struct {
	// Mode 为 auto / manual / batch；auto 时受工程开关约束。
	Mode string
	// Langs 为空时取工程全部非主语言。
	Langs []string
	// SlotPath 非空时只派发该槽位（单条 AI 翻译）。
	SlotPath string
	// Limit 为本次最多入队数，0 取工程设置。
	Limit int
}

type aiDraftKey struct{ lang, path, hash string }
type aiDraftPlan struct {
	jobs   []l10nmodel.Job
	byLang map[string]int
	total  int
}

// planAIDrafts 在已保存的原文、译文和活动作业上计算。编辑页只计数，提交时按上限生成写入批次。
func (s *Service) planAIDrafts(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string, slots []l10n.SourceSlot, rows []l10n.Row, opt EnqueueOptions, syncState, draftState string) (aiDraftPlan, error) {
	plan := aiDraftPlan{byLang: make(map[string]int)}
	active, err := s.jobs.ActiveJobsTx(ctx, tx, projectID, entityType, entityID)
	if err != nil {
		return plan, err
	}
	seen := make(map[aiDraftKey]bool, len(active))
	for _, job := range active {
		seen[aiDraftKey{job.Lang, job.SlotPath, job.SourceHash}] = true
	}
	index := make(map[string]l10n.Row, len(rows))
	for _, row := range rows {
		index[row.Lang+l10n.PathSeparator+row.SlotPath] = row
	}
	for _, lang := range opt.Langs {
		for _, slot := range slots {
			if opt.SlotPath != "" && slot.Path != opt.SlotPath || slot.Kind == l10n.KindMedia || strings.TrimSpace(slot.Text) == "" {
				continue
			}
			hash, herr := l10n.SourceHash(slot.Text, slot.Kind)
			key := aiDraftKey{lang, slot.Path, hash}
			if herr != nil || seen[key] {
				continue
			}
			row, ok := index[lang+l10n.PathSeparator+slot.Path]
			if !needsAIDraft(row, ok, hash) {
				continue
			}
			if (syncState != "" || draftState != "") && len(filterSlotsForAI([]SlotView{slotView(slot, row)}, syncState, draftState)) == 0 {
				continue
			}
			seen[key] = true
			plan.byLang[lang]++
			plan.total++
			if opt.Limit > 0 {
				plan.jobs = append(plan.jobs, l10nmodel.Job{
					ProjectID: projectID, EntityType: entityType, EntityID: entityID,
					SlotPath: slot.Path, Lang: lang, FieldKind: string(slot.Kind),
					SourceHash: hash, Mode: opt.Mode, Status: l10nmodel.JobPending,
				})
				if len(plan.jobs) == opt.Limit {
					return plan, nil
				}
			}
		}
	}
	return plan, nil
}

// EnqueueEntity 把实体缺失/失配的槽位派发成 AI 作业。
//
// 幂等由 (project, entity, slot, lang, source_hash) 上的部分唯一索引保证：
// 重复调用只会补入尚未排队的槽位。
func (s *Service) EnqueueEntity(ctx context.Context, projectID, entityType, entityID string, opt EnqueueOptions) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	if strings.TrimSpace(entityID) == "" || strings.TrimSpace(projectID) == "" {
		return 0, l10nenums.Err(l10nenums.ErrInvalidParam)
	}
	if opt.Mode == "" {
		opt.Mode = l10nmodel.JobModeManual
	}
	setting, err := s.settings.Get(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if opt.Mode == l10nmodel.JobModeAuto && !setting.AutoTranslate {
		return 0, nil
	}
	if s.translator == nil {
		return 0, l10nenums.Err(l10nenums.ErrNoAI)
	}
	allowed, err := s.translationLangs(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if len(opt.Langs) == 0 {
		opt.Langs = allowed
	}
	for _, lang := range opt.Langs {
		if !slices.Contains(allowed, lang) {
			return 0, l10nenums.Err(l10nenums.ErrInvalidParam)
		}
	}
	if len(opt.Langs) == 0 {
		return 0, nil
	}
	if opt.Limit <= 0 || opt.Limit > setting.BatchLimit {
		opt.Limit = setting.BatchLimit
	}
	return s.enqueueEntity(ctx, projectID, entityType, entityID, opt, "", "")
}

func (s *Service) enqueueEntity(ctx context.Context, projectID, entityType, entityID string, opt EnqueueOptions, syncState, draftState string) (int, error) {
	queued, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (int, error) {
		provider, ok := s.registry.ProviderOf(entityType)
		if !ok {
			return 0, l10nenums.Err(l10nenums.ErrBadEntity)
		}
		if err := provider.VerifyOwner(ctx, tx, projectID, entityID); err != nil {
			return 0, facingL10nErr(err)
		}
		slots, err := provider.Slots(ctx, tx, projectID, entityID)
		if err != nil {
			return 0, facingL10nErr(err)
		}
		rows, err := s.model.Rows(ctx, tx, projectID, l10n.Query{
			EntityType: entityType, EntityIDs: []string{entityID},
		})
		if err != nil {
			return 0, err
		}
		plan, err := s.planAIDrafts(ctx, tx, projectID, entityType, entityID, slots, rows, opt, syncState, draftState)
		if err != nil {
			return 0, err
		}
		return s.jobs.CreateBatchTx(ctx, tx, plan.jobs)
	})
	if err == nil && queued > 0 {
		s.wakeWorkers(projectID)
	}
	return queued, err
}

// EnqueueAuto 是事件驱动入口：工程开启自动预译时异步补齐 missing / stale 槽位。
//
// 用 context.WithoutCancel 保留请求作用域的工程事实，同时避免请求结束取消后台补译。
func (s *Service) EnqueueAuto(ctx context.Context, projectID, entityType, entityID string) {
	if s == nil || s.translator == nil || strings.TrimSpace(projectID) == "" || strings.TrimSpace(entityID) == "" {
		return
	}
	base := context.WithoutCancel(ctx)
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Scene("l10n").With("project_id", projectID).With("panic", recovered).
					Error(nil, "自动预译后台补译协程发生 panic，已忽略")
			}
		}()
		runCtx, cancel := context.WithTimeout(base, 30*time.Second)
		defer cancel()
		if _, err := s.EnqueueEntity(runCtx, projectID, entityType, entityID, EnqueueOptions{Mode: l10nmodel.JobModeAuto}); err != nil {
			logger.Scene("l10n").With("project_id", projectID).With("entity_type", entityType).With("entity_id", entityID).
				Error(err, "自动预译后台补译入队失败")
		}
	}()
}

// needsAIDraft 判断槽位是否仍需要 AI 生成草稿。
//
// 已同步（已审译文对应当前原文）不需要；已有对应当前原文的草稿也不需要，
// 且人工草稿永远不被 AI 覆盖。
func needsAIDraft(row l10n.Row, hasRow bool, sourceHash string) bool {
	if !hasRow {
		return true
	}
	if row.ApprovedText != nil && row.ApprovedSourceHash != nil && *row.ApprovedSourceHash == sourceHash {
		return false
	}
	if row.DraftText != nil && (row.DraftEngine == nil || *row.DraftEngine != l10n.EngineAI || row.DraftSourceHash != nil && *row.DraftSourceHash == sourceHash) {
		return false
	}
	return true
}

// translationLangs 返回工程需要翻译的语种（去掉主语言）。
func (s *Service) translationLangs(ctx context.Context, projectID string) ([]string, error) {
	langs, defaultLang, err := s.LocalesOf(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(defaultLang) == "" {
		return nil, nil
	}
	out := make([]string, 0, len(langs))
	for _, lang := range langs {
		lang = strings.TrimSpace(lang)
		if lang == "" || strings.EqualFold(lang, strings.TrimSpace(defaultLang)) || slices.Contains(out, lang) {
			continue
		}
		out = append(out, lang)
	}
	return out, nil
}

// EnqueueBatch 按翻译中心当前筛选批量派发：sync 取 missing / stale / synced，draft 取 draft_ready / draft_stale。
func (s *Service) EnqueueBatch(ctx context.Context, projectID, entityType, lang, keyword, syncState, draftState string, limit int) (int, error) {
	if s.translator == nil {
		return 0, l10nenums.Err(l10nenums.ErrNoAI)
	}
	allowed, err := s.translationLangs(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if !slices.Contains(allowed, lang) {
		return 0, l10nenums.Err(l10nenums.ErrInvalidParam)
	}
	setting, err := s.settings.Get(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if limit <= 0 || limit > setting.BatchLimit {
		limit = setting.BatchLimit
	}
	const pageSize = 100
	total := 0
	for page := 1; total < limit; page++ {
		entities, lerr := s.directory.List(ctx, projectID, entityType, l10ncontract.EntityQuery{
			Page: page, Limit: pageSize, Keyword: strings.TrimSpace(keyword),
		})
		if lerr != nil {
			return total, lerr
		}
		if len(entities.Items) == 0 {
			break
		}
		for _, item := range entities.Items {
			if total >= limit {
				break
			}
			n, eerr := s.enqueueEntity(ctx, projectID, entityType, item.ID, EnqueueOptions{
				Mode: l10nmodel.JobModeBatch, Langs: []string{lang}, Limit: limit - total,
			}, syncState, draftState)
			if eerr != nil {
				return total, eerr
			}
			total += n
		}
		if int64(page*pageSize) >= entities.Total {
			break
		}
	}
	return total, nil
}

// filterSlotsForAI 按翻译中心的同步度/草稿两维筛选槽位（draft 取 draft_ready / draft_stale）。
func filterSlotsForAI(rows []SlotView, syncState, draftState string) []SlotView {
	syncFilters := normalizeSyncFilters(syncState, nil)
	draftState = strings.TrimSpace(draftState)
	out := make([]SlotView, 0, len(rows))
	for _, row := range rows {
		if row.Kind == l10n.KindMedia || strings.TrimSpace(row.Source) == "" {
			continue
		}
		if len(syncFilters) > 0 && !matchSlotSyncAny(row, syncFilters) {
			continue
		}
		switch draftState {
		case "draft_ready":
			if row.Draft == "" || row.DraftStale {
				continue
			}
		case "draft_stale":
			if row.Draft == "" || !row.DraftStale {
				continue
			}
		}
		out = append(out, row)
	}
	return out
}

func matchSlotSyncAny(row SlotView, syncFilters []string) bool {
	for _, want := range syncFilters {
		switch want {
		case "missing":
			if row.Missing {
				return true
			}
		case "stale":
			if row.Stale {
				return true
			}
		case "synced":
			if row.Synced {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// CancelEntity 取消实体下所有排队与执行中的 AI 作业。
func (s *Service) CancelEntity(ctx context.Context, projectID, entityType, entityID string) (int64, error) {
	return rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (int64, error) {
		return s.jobs.CancelEntityTx(ctx, tx, projectID, entityType, entityID)
	})
}

// ActiveJobPaths 返回实体下仍在排队/执行的槽位键（lang + path），供编辑面标记「AI 翻译中」。
func (s *Service) ActiveJobPaths(ctx context.Context, projectID, entityType, entityID string) (map[string]bool, error) {
	jobs, err := s.jobs.ProjectJobs(ctx, projectID, entityType, entityID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(jobs))
	for _, job := range jobs {
		out[job.Lang+l10n.PathSeparator+job.SlotPath] = true
	}
	return out, nil
}
