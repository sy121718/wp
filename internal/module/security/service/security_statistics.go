package securityservice

import (
	"context"
	"database/sql"
	"time"

	securitydto "go_wp/internal/module/security/dto"
	securityenums "go_wp/internal/module/security/enums"
	securitymodel "go_wp/internal/module/security/model"
	"go_wp/pkg/database"
	"gorm.io/gorm"
)

type Counts = securitymodel.EventCounts
type Daily = securitymodel.DailyRow
type RuleCount = securitymodel.RuleCount
type DimensionCount = securitymodel.DimensionCount
type CountryCount = securitymodel.CountryCount

// Statistics 是真实观察事件的汇总，不带样式、攻击判定或虚构的请求分母。
type Statistics struct {
	Range                          string
	From, Until, AsOf              time.Time
	Today, Period                  Counts
	Trend                          []Daily
	TopRules                       []RuleCount
	TopIPs, TopRoutes, TopCoverage []DimensionCount
	Countries                      []CountryCount
	UnlocatedEvents                int64
}

func statisticsScope(key string, now time.Time) (string, securitymodel.StatisticsScope, error) {
	if key == "" {
		key = "7d"
	}
	if key != "today" && key != "7d" {
		return "", securitymodel.StatisticsScope{}, securityenums.Err(securityenums.ErrConfig)
	}
	now = now.UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	from := today
	if key == "7d" {
		from = today.AddDate(0, 0, -6)
	}
	return key, securitymodel.StatisticsScope{From: from, Until: now, Today: today, TopLimit: 10}, nil
}

func (s *Service) Overview(ctx context.Context, userID uint64, query *securitydto.StatisticsQuery) (*State, error) {
	state, err := s.State(ctx, userID)
	if err != nil {
		return nil, err
	}
	key := ""
	if query != nil {
		key = query.Range
	}
	key, scope, err := statisticsScope(key, time.Now())
	if err != nil {
		return nil, err
	}
	rows, err := database.WithTx(ctx, s.db, func(tx *gorm.DB) (securitymodel.StatisticsRows, error) {
		return s.model.StatisticsTx(tx.Statement.Context, tx, scope)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	byDay := make(map[string]Daily, len(rows.Daily))
	for _, row := range rows.Daily {
		byDay[row.Day] = row
	}
	trend := make([]Daily, 0, 7)
	for day := scope.From; !day.After(scope.Today); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		row := byDay[key]
		row.Day = key
		trend = append(trend, row)
	}
	state.Statistics = &Statistics{Range: key, From: scope.From, Until: scope.Until, AsOf: scope.Until, Today: rows.Today, Period: rows.Period, Trend: trend, TopRules: rows.TopRules, TopIPs: rows.TopIPs, TopRoutes: rows.TopRoutes, TopCoverage: rows.TopCoverage, Countries: rows.Countries, UnlocatedEvents: rows.Period.UnlocatedEvents}
	return state, nil
}
