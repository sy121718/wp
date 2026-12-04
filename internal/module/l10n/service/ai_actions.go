package l10nservice

import (
	"context"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
	l10nmodel "go_wp/internal/module/l10n/model"
)

// ApproveBatch 批量审核通过当前筛选下的草稿。
//
// 逐条走 ApproveDraft（同一写入服务、同一乐观锁）；任一条冲突即中止并返回错误，
// 由调用方提示「刷新后重试」——不静默跳过、不做部分生效。
func (s *Service) ApproveBatch(ctx context.Context, projectID, entityType, lang, syncState, draftState string, limit int) (int, error) {
	setting, err := s.settings.Get(ctx, projectID)
	if err != nil {
		return 0, err
	}
	if limit <= 0 || limit > setting.BatchLimit {
		limit = setting.BatchLimit
	}
	entities, err := s.directory.List(ctx, projectID, entityType, l10nEntityQuery(limit))
	if err != nil {
		return 0, err
	}
	approved := 0
	for _, item := range entities.Items {
		if approved >= limit {
			break
		}
		detail, derr := s.EntityDetailOf(ctx, projectID, entityType, item.ID, lang)
		if derr != nil {
			return approved, derr
		}
		for _, slot := range detail.Slots {
			if approved >= limit {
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
			if _, aerr := s.ApproveDraft(ctx, ApproveInput{
				ProjectID: projectID, EntityType: entityType, EntityID: item.ID,
				SlotPath: slot.Path, Lang: lang,
				ExpectedVersion: slot.Version, ExpectedSourceHash: slot.DraftSourceHash,
			}); aerr != nil {
				return approved, aerr
			}
			approved++
		}
	}
	return approved, nil
}

// l10nEntityQuery 构造目录查询：批量动作按实体上限取一页候选。
func l10nEntityQuery(limit int) l10ncontract.EntityQuery {
	return l10ncontract.EntityQuery{Page: 1, Limit: limit}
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
