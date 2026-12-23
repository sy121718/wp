package mailservice

import (
	"context"
	"errors"
	"go_wp/pkg/queue"
	"gorm.io/gorm"
	"hash/fnv"
	"time"

	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
)

// ABSampleBucket 按 contact_id 哈希做确定性分桶（0~99）：同一联系人永远落同一桶，
// 保证「样本组」与「剩余受众」划分可复现，不用随机数。
func ABSampleBucket(contactID uint64) int {
	h := fnv.New32a()
	var b [8]byte
	for i := 0; i < 8; i++ {
		b[i] = byte(contactID >> (8 * i))
	}
	_, _ = h.Write(b[:])
	return int(h.Sum32() % 100)
}

// ABVariantFor 按样本比例把联系人确定性地分到变体组（测试阶段）；返回 nil 表示不在样本内。
func ABVariantFor(contactID uint64, variants []*mailmodel.MailCampaignVariantEntity, samplePct int) *mailmodel.MailCampaignVariantEntity {
	if samplePct <= 0 || samplePct > 50 || len(variants) == 0 {
		return nil
	}
	if ABSampleBucket(contactID) >= samplePct {
		return nil
	}
	// 样本内再按哈希均匀分到各变体。
	idx := int((contactID / 7) % uint64(len(variants)))
	return variants[idx]
}

// ABWinner 依据指标选择胜者：open 或 click，按绝对数（样本组人数一致时分桶均匀）。
// 并列取标签靠前者，保证确定性。
func ABWinner(variants []*mailmodel.MailCampaignVariantEntity, metric string) *mailmodel.MailCampaignVariantEntity {
	if len(variants) == 0 {
		return nil
	}
	best := variants[0]
	for _, v := range variants[1:] {
		if abMetricValue(v, metric) > abMetricValue(best, metric) {
			best = v
		}
	}
	return best
}

func abMetricValue(v *mailmodel.MailCampaignVariantEntity, metric string) int {
	if metric == "click" {
		return v.ClickCount
	}
	return v.OpenCount
}

// SelectABWinner 统计并标记胜者（自动选胜者时由调度任务调用）。
// 选出胜者后把活动切到补发阶段，用胜者给样本外受众补发（阶段 2 完成后才置 sent）。
func (s *Service) SelectABWinner(ctx context.Context, campaignID uint64) (*mailmodel.MailCampaignVariantEntity, error) {
	winner, _, err := s.selectWinner(ctx, campaignID, false)
	return winner, err
}

// 并发调度只允许第一个选胜者的事务派发补发任务。手动重试读取已定结果。
func (s *Service) selectWinner(ctx context.Context, campaignID uint64, automatic bool) (winner *mailmodel.MailCampaignVariantEntity, selected bool, err error) {
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		rows, err := s.m.CampaignsByIDsTx(ctx, tx, []uint64{campaignID})
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return mailenums.Err(mailenums.ErrCampaignNotFound)
		}
		c := rows[0]
		if automatic && (!c.ABEnabled || !c.ABAutoWinner || c.Status != mailmodel.CampaignStatusSending || c.StartedAt == nil || time.Now().Before(c.StartedAt.Add(time.Duration(c.ABWaitHours)*time.Hour))) {
			return nil
		}
		variants, err := s.m.LockVariantsTx(ctx, tx, campaignID)
		if err != nil {
			return err
		}
		for _, v := range variants {
			if v.IsWinner {
				winner = v
				return nil
			}
		}
		if !c.ABEnabled || c.Status != mailmodel.CampaignStatusSending || len(variants) == 0 {
			return mailenums.Err(mailenums.ErrInvalidParam)
		}
		winner = ABWinner(variants, c.ABMetric)
		if err = s.m.MarkVariantWinnerTx(ctx, tx, campaignID, winner.ID); err != nil {
			return err
		}
		payload := CampaignDispatchPayload{CampaignID: campaignID, Phase: campaignPhaseFull}
		err = queue.EnqueueTx(ctx, tx, TaskMailCampaignDispatch, payload, queue.WithQueue("default"), queue.WithMaxRetry(3))
		if errors.Is(err, queue.ErrTxEnqueueUnsupported) {
			err = enqueueCampaignDispatch(payload)
		}
		if err != nil {
			return err
		}
		winner.IsWinner = true
		selected = true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return winner, selected, nil
}
