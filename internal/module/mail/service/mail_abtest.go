package mailservice

import (
	"context"
	"hash/fnv"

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
	c, err := s.m.GetCampaign(ctx, campaignID)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrCampaignNotFound)
	}
	variants, verr := s.m.ListVariants(ctx, campaignID)
	if verr != nil {
		return nil, verr
	}
	if len(variants) == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	winner := ABWinner(variants, c.ABMetric)
	if winner == nil {
		return nil, nil
	}
	if err := s.m.MarkVariantWinner(ctx, campaignID, winner.ID); err != nil {
		return nil, err
	}
	winner.IsWinner = true
	// 胜者确定后补发剩余受众：样本外仍是 pending，切成 full 阶段后按胜者入队。
	if c.Status == mailmodel.CampaignStatusSending {
		if err := enqueueCampaignDispatch(CampaignDispatchPayload{
			CampaignID: campaignID, AfterID: 0, Phase: campaignPhaseFull,
		}); err != nil {
			return winner, err
		}
	}
	return winner, nil
}
