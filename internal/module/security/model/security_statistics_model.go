package securitymodel

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// EventCounts 均以已持久化观察事件为口径，不是全量 HTTP 请求计数。
type EventCounts struct {
	Events          int64 `gorm:"column:events"`
	MatchedEvents   int64 `gorm:"column:matched_events"`
	LimitedEvents   int64 `gorm:"column:limited_events"`
	ErrorEvents     int64 `gorm:"column:error_events"`
	RuleMatches     int64 `gorm:"column:rule_matches"`
	UnlocatedEvents int64 `gorm:"column:unlocated_events"`
}

type DailyRow struct {
	Day         string `gorm:"column:day"`
	EventCounts `gorm:"embedded"`
}

type RuleCount struct {
	RuleID  int   `gorm:"column:rule_id"`
	Events  int64 `gorm:"column:events"`
	Matches int64 `gorm:"column:matches"`
}

type DimensionCount struct {
	Value       string `gorm:"column:value"`
	EventCounts `gorm:"embedded"`
}

type CountryCount struct {
	CountryCode string `gorm:"column:country_code"`
	EventCounts `gorm:"embedded"`
}

type StatisticsScope struct {
	From, Until, Today time.Time
	TopLimit           int
}

type StatisticsRows struct {
	Period                         EventCounts
	Today                          EventCounts
	Daily                          []DailyRow
	TopRules                       []RuleCount
	TopIPs, TopRoutes, TopCoverage []DimensionCount
	Countries                      []CountryCount
}

const eventCountColumns = `COUNT(*) AS events,
	COUNT(*) FILTER (WHERE jsonb_array_length(matches) > 0) AS matched_events,
	COUNT(*) FILTER (WHERE body_inspection NOT IN ('none','full')) AS limited_events,
	COUNT(*) FILTER (WHERE inspection_error) AS error_events,
	COALESCE(SUM(jsonb_array_length(matches)),0) AS rule_matches,
	COUNT(*) FILTER (WHERE country_code = '') AS unlocated_events`

func (m *Model) statisticsQuery(ctx context.Context, scope StatisticsScope) *gorm.DB {
	return m.db.WithContext(ctx).Model(&EventEntity{}).Where("create_time >= ? AND create_time < ?", scope.From, scope.Until)
}

// StatisticsTx 在 service 的只读快照内聚合完整时间范围；只有 Top 排名结果受条数上限约束。
func (m *Model) StatisticsTx(ctx context.Context, tx *gorm.DB, scope StatisticsScope) (StatisticsRows, error) {
	m = &Model{db: tx}
	var out StatisticsRows
	var summary struct {
		EventCounts `gorm:"embedded"`
		Today       EventCounts `gorm:"embedded;embeddedPrefix:today_"`
	}
	const todayColumns = `COUNT(*) FILTER (WHERE create_time >= ?) AS today_events,
		COUNT(*) FILTER (WHERE create_time >= ? AND jsonb_array_length(matches)>0) AS today_matched_events,
		COUNT(*) FILTER (WHERE create_time >= ? AND body_inspection NOT IN ('none','full')) AS today_limited_events,
		COUNT(*) FILTER (WHERE create_time >= ? AND inspection_error) AS today_error_events,
		COALESCE(SUM(jsonb_array_length(matches)) FILTER (WHERE create_time >= ?),0) AS today_rule_matches,
		COUNT(*) FILTER (WHERE create_time >= ? AND country_code = '') AS today_unlocated_events`
	if err := m.statisticsQuery(ctx, scope).Select(eventCountColumns+", "+todayColumns, scope.Today, scope.Today, scope.Today, scope.Today, scope.Today, scope.Today).Scan(&summary).Error; err != nil {
		return out, err
	}
	out.Period, out.Today = summary.EventCounts, summary.Today
	if err := m.statisticsQuery(ctx, scope).Select("to_char(create_time AT TIME ZONE 'UTC','YYYY-MM-DD') AS day, " + eventCountColumns).Group("day").Order("day ASC").Scan(&out.Daily).Error; err != nil {
		return out, err
	}
	if err := m.statisticsQuery(ctx, scope).
		Joins("CROSS JOIN LATERAL jsonb_array_elements(matches) AS matched_rule(value)").
		Select("(matched_rule.value->>'id')::integer AS rule_id, COUNT(DISTINCT sys_security_events.id) AS events, COUNT(*) AS matches").
		Group("rule_id").Order("matches DESC, rule_id ASC").Limit(scope.TopLimit).Scan(&out.TopRules).Error; err != nil {
		return out, err
	}
	var err error
	if out.TopIPs, err = m.dimensionTop(ctx, scope, "client_ip"); err != nil {
		return out, err
	}
	if out.TopRoutes, err = m.dimensionTop(ctx, scope, "route"); err != nil {
		return out, err
	}
	if out.TopCoverage, err = m.dimensionTop(ctx, scope, "body_inspection"); err != nil {
		return out, err
	}
	// 两位大写字母只有 676 种语法可能；输出所有已定位分组，不截成 Top10。
	if err := m.statisticsQuery(ctx, scope).Where("country_code <> ''").Select("country_code, " + eventCountColumns).Group("country_code").Order("events DESC, country_code ASC").Limit(676).Scan(&out.Countries).Error; err != nil {
		return out, err
	}
	return out, nil
}

// dimensionTop 的列名只来自本文件三个固定调用点，不接收外部输入。
func (m *Model) dimensionTop(ctx context.Context, scope StatisticsScope, column string) ([]DimensionCount, error) {
	var rows []DimensionCount
	err := m.statisticsQuery(ctx, scope).Select(column + " AS value, " + eventCountColumns).Group(column).Order("events DESC, value ASC").Limit(scope.TopLimit).Scan(&rows).Error
	return rows, err
}
