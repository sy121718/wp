package l10nservice

import (
	"context"
	"strings"

	"gorm.io/gorm"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nenums "go_wp/internal/module/l10n/enums"
	l10nmodel "go_wp/internal/module/l10n/model"
	"go_wp/pkg/rls"
)

// ApproveBatch 批量审核通过当前筛选下的草稿。
//
// 先跨页收集符合筛选条件的待审槽位（按 limit 封顶），再在单一 RLS 事务内原子提交：
// 任一条冲突即整批回滚并返回错误，不静默跳过、不做部分生效。
func (s *Service) ApproveBatch(ctx context.Context, projectID, entityType, lang, keyword, syncState, draftState string, limit int) (int, error) {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return 0, l10nenums.Err(l10nenums.ErrInvalidParam)
	}
	setting, err := s.settings.Get(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if limit <= 0 || limit > setting.BatchLimit {
		limit = setting.BatchLimit
	}
	var pending []ApproveInput
	const pageSize = 100
	for page := 1; len(pending) < limit; page++ {
		entities, lerr := s.directory.List(ctx, projectID, entityType, l10ncontract.EntityQuery{
			Page: page, Limit: pageSize, Keyword: strings.TrimSpace(keyword),
		})
		if lerr != nil {
			return 0, lerr
		}
		if len(entities.Items) == 0 {
			break
		}
		for _, item := range entities.Items {
			if len(pending) >= limit {
				break
			}
			detail, derr := s.EntityDetailOf(ctx, projectID, entityType, item.ID, lang)
			if derr != nil {
				return 0, derr
			}
			for _, slot := range detail.Slots {
				if len(pending) >= limit {
					break
				}
				if strings.TrimSpace(slot.Draft) == "" || slot.DraftStale {
					continue
				}
				if syncState != "" || draftState != "" {
					if kept := filterSlotsForAI([]SlotView{slot}, syncState, draftState); len(kept) == 0 {
						continue
					}
				}
				pending = append(pending, ApproveInput{
					ProjectID: projectID, EntityType: entityType, EntityID: item.ID,
					SlotPath: slot.Path, Lang: lang,
					ExpectedVersion: slot.Version, ExpectedSourceHash: slot.DraftSourceHash,
				})
			}
		}
		if int64(page*pageSize) >= entities.Total {
			break
		}
	}
	if len(pending) == 0 {
		return 0, nil
	}
	approved, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (int, error) {
		for _, in := range pending {
			if _, aerr := s.approveDraftTx(ctx, tx, in); aerr != nil {
				return 0, aerr
			}
		}
		return len(pending), nil
	})
	if err != nil {
		return 0, mapWriteError(err)
	}
	seenEntities := make(map[string]bool, len(pending))
	for _, in := range pending {
		if !seenEntities[in.EntityID] {
			seenEntities[in.EntityID] = true
			s.invalidateEntity(ctx, in.EntityType, in.EntityID)
		}
	}
	return approved, nil
}

// JobModeOf 把端点动作映射成作业来源（auto 只由事件驱动使用）。
func JobModeOf(mode string) string {
	switch strings.TrimSpace(mode) {
	case l10nmodel.JobModeAuto:
		return l10nmodel.JobModeAuto
	case l10nmodel.JobModeBatch:
		return l10nmodel.JobModeBatch
	default:
		return l10nmodel.JobModeManual
	}
}
