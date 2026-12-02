package mailservice

import (
	"context"
	"time"

	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/logger"
)

const (
	// segmentJoinBatch 是单轮每个分群评估的联系人批量。
	segmentJoinBatch = 500
	// segmentJoinMaxPerRound 是单轮最多触发的实例数，避免一次回填把队列压满。
	segmentJoinMaxPerRound = 2000
)

// ScanSegmentJoins 增量扫描分群新增成员并触发 segment_joined 自动化。
//
// 分群是「条件树」而非实体成员表，没有天然的加入事件；这里按联系人 id 水位做增量评估：
// 每个分群记住上次扫到的 id，下一轮只评估新出现的联系人（新导入/新订阅/字段变更后重扫）。
// 这是近似实现：已在库的联系人因画像变化「新落入」分群时不会立刻命中，
// 要等其 id 大于水位——用条件树重扫全量成本过高，且会把历史成员一次性全部触发。
func (s *Service) ScanSegmentJoins(ctx context.Context, limit int) (fired int, err error) {
	if limit <= 0 {
		limit = segmentJoinBatch
	}
	segments, lerr := s.m.ListActiveSegmentsAfterID(ctx, 0, 100)
	if lerr != nil {
		return 0, lerr
	}
	now := time.Now()
	for _, seg := range segments {
		if ctx.Err() != nil {
			break
		}
		if fired >= segmentJoinMaxPerRound {
			break
		}
		rawMap := map[string]any(seg.ConditionJSON)
		watermark, werr := s.m.SegmentWatermark(ctx, seg.ID)
		if werr != nil {
			return fired, werr
		}
		contacts, cerr := s.m.ListContactsAfterID(ctx, watermark, limit)
		if cerr != nil {
			return fired, cerr
		}
		if len(contacts) == 0 {
			continue
		}
		for _, contact := range contacts {
			if context.Canceled == ctx.Err() {
				break
			}
			if contact.Status != mailmodel.ContactStatusSubscribed {
				continue
			}
			ok, eerr := s.EvalSegmentTree(ctx, contact, rawMap)
			if eerr != nil {
				// 单条条件求值失败（例如事件子查询）不推进该联系人的判定，留给下一轮。
				logger.Scene("mail").With("segment_id", seg.ID).With("contact_id", contact.ID).
					Error(eerr, "分群成员判定失败")
				continue
			}
			if !ok {
				continue
			}
			if _, serr := s.StartRunsByTrigger(ctx, mailmodel.TriggerSegmentJoined, contact.ID,
				map[string]any{"segment_id": seg.ID}); serr != nil {
				logger.Scene("mail").With("segment_id", seg.ID).With("contact_id", contact.ID).
					Error(serr, "分群加入触发失败（不影响后续联系人）")
				continue
			}
			fired++
		}
		// 水位推进到本批最后一条：即使部分联系人求值失败也不再回头重扫（避免重复触发）。
		if err := s.m.SetSegmentWatermark(ctx, seg.ID, contacts[len(contacts)-1].ID, now); err != nil {
			return fired, err
		}
	}
	return fired, nil
}
