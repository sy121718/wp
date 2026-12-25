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
	out := make([]maildto.AccountHealthItem, 0, len(accounts))
	if len(accounts) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(accounts))
	for _, acc := range accounts {
		ids = append(ids, acc.ID)
	}
	now := time.Now()
	stats, herr := s.m.AccountHealthStats(ctx, ids, now.Add(-7*24*time.Hour), startOfDay(now))
	if herr != nil {
		return nil, herr
	}
	for _, acc := range accounts {
		st := stats[acc.ID]
		item := maildto.AccountHealthItem{
			ID: acc.ID, Name: acc.Name, Purpose: acc.Purpose, Status: acc.Status,
			Sent7: st.Sent7, Bounced7: st.Bounced7, UsedToday: st.UsedToday,
			DailyLimit: acc.DailyLimit, RatePerHour: acc.RatePerHour,
		}
		if st.Sent7 > 0 {
			item.BounceRate = round1(float64(st.Bounced7) / float64(st.Sent7) * 100)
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
