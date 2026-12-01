package mailservice

import (
	"context"
	"time"

	maildto "go_wp/internal/module/mail/dto"
)

// Dashboard 返回近 N 天按日聚合的投递与互动事实（统一口径：UTC 日桶、去重联系人、默认排除机器人）。
func (s *Service) Dashboard(ctx context.Context, days int, includeBot bool) (*maildto.DashboardResp, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -(days - 1))
	buckets, err := s.m.StatsSince(ctx, since, includeBot)
	if err != nil {
		return nil, err
	}
	res := &maildto.DashboardResp{Days: days, IncludeBot: includeBot, Buckets: make([]maildto.DashboardBucket, 0, len(buckets))}
	for _, b := range buckets {
		res.Buckets = append(res.Buckets, maildto.DashboardBucket{
			Day: b.Day, Sent: b.Sent, Delivered: b.Delivered,
			Opened: b.Opened, Clicked: b.Clicked, Bounced: b.Bounced,
			Complaint: b.Complaint, Unsub: b.Unsub,
		})
	}
	return res, nil
}

// AccountHealth 返回每个账号的近 7 天健康事实（退信率、投诉率、日用量/日限、限速、熔断、最近检测）。
func (s *Service) AccountHealth(ctx context.Context) ([]maildto.AccountHealthItem, error) {
	accounts, err := s.m.ListAccounts(ctx, "", false)
	if err != nil {
		return nil, err
	}
	since := time.Now().Add(-7 * 24 * time.Hour)
	dayStart := startOfDay(time.Now())
	out := make([]maildto.AccountHealthItem, 0, len(accounts))
	for _, acc := range accounts {
		sent7, bounced7, herr := s.m.SentAndBounced24h(ctx, acc.ID, since)
		if herr != nil {
			return nil, herr
		}
		usedToday, _ := s.m.CountSentSince(ctx, acc.ID, dayStart)
		item := maildto.AccountHealthItem{
			ID: acc.ID, Name: acc.Name, Purpose: acc.Purpose, Status: acc.Status,
			Sent7: sent7, Bounced7: bounced7, UsedToday: usedToday,
			DailyLimit: acc.DailyLimit, RatePerHour: acc.RatePerHour,
		}
		if sent7 > 0 {
			item.BounceRate = round1(float64(bounced7) / float64(sent7) * 100)
		}
		if acc.PauseReason != nil {
			item.PauseReason = *acc.PauseReason
		}
		if acc.LastCheckAt != nil {
			item.LastCheckAt = acc.LastCheckAt.Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return out, nil
}
