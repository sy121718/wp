package mailservice

import (
	"context"

	mailmodel "go_wp/internal/module/mail/model"
)

// 活动不可启动的原因 key（前端模板按 key 取词，后端只给事实）。
const (
	BlockerNoTemplate = "mailBlockNoTpl"
	BlockerNoAudience = "mailBlockNoAudience"
	BlockerAccountOff = "mailBlockAccount"
	BlockerNoBaseURL  = "mailBlockNoBase"
)

// CampaignBlockers 返回活动不能启动的原因列表；空表示可启动。
func (s *Service) CampaignBlockers(ctx context.Context, campaignID uint64) ([]string, error) {
	c, err := s.m.GetCampaign(ctx, campaignID)
	if err != nil {
		return nil, nil
	}
	var out []string
	if _, terr := s.m.GetTemplateByID(ctx, c.TemplateID); terr != nil {
		out = append(out, BlockerNoTemplate)
	}
	cond, cerr := s.campaignAudienceCondition(ctx, c)
	if cerr == nil {
		if total, qerr := s.m.CountContactsByCondition(ctx, cond.SQL, cond.Args, true); qerr == nil && total == 0 {
			out = append(out, BlockerNoAudience)
		}
	} else {
		out = append(out, BlockerNoAudience)
	}
	if acc, aerr := s.m.GetAccount(ctx, c.AccountID); aerr != nil || acc.Status != mailmodel.AccountStatusEnabled {
		out = append(out, BlockerAccountOff)
	}
	if trackingBaseURLMissing() {
		out = append(out, BlockerNoBaseURL)
	}
	return out, nil
}

func trackingBaseURLMissing() bool {
	_, err := trackingBaseURL()
	return err != nil
}
