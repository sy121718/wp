package analyticsdto

import "time"

const (
	SourceDetail = "detail"

	SourceSummary = "summary"

	// VisitorsMetricUnique 表示访客数为窗口内精确去重独立访客（COUNT(DISTINCT visitor_hash)）。
	VisitorsMetricUnique = "unique"
	// VisitorsMetricVisitorDays 表示窗口内存在已过期被清理的历史明细，跨天无法精确去重，退化为日访客求和（访客人日）。
	VisitorsMetricVisitorDays = "visitor_days"
)

type DailyCount struct {
	Day string `json:"day"`

	Views int64 `json:"views"`

	Visitors int64 `json:"visitors"`
}

type PathCount struct {
	Path     string  `json:"path"`
	Views    int64   `json:"views"`
	Visitors int64   `json:"visitors"`
	SharePct float64 `json:"sharePct,omitempty"`
}

type RankCount struct {
	Value    string `json:"value"`
	Views    int64  `json:"views"`
	Visitors int64  `json:"visitors"`
}

// SessionTrail 保留一个匿名会话最近的页面顺序，不输出任何访客标识。
type SessionTrail struct {
	LastView time.Time
	Paths    []string
}

type SummaryResp struct {
	Vitals    VitalsSummary  `json:"-"`
	Trails    []SessionTrail `json:"-"`
	ProjectID string         `json:"projectId"`
	SiteID    string         `json:"siteId,omitempty"`

	From string `json:"from"`
	To   string `json:"to"`

	Total int64 `json:"total"`

	Visitors int64 `json:"visitors"`

	Daily []DailyCount `json:"daily"`

	Paths []PathCount `json:"paths"`

	PathTotal int64 `json:"pathTotal"`

	PathPage  int `json:"pathPage"`
	PathLimit int `json:"pathLimit"`

	Referrers []RankCount `json:"referrers"`
	UAClasses []RankCount `json:"uaClasses"`
	Langs     []RankCount `json:"langs"`

	RankLimit int `json:"rankLimit"`

	BreakdownSource string `json:"breakdownSource"`

	Source string `json:"source"`

	VisitorsMetric string `json:"visitorsMetric,omitempty"`

	PathNextAfterViews int64  `json:"pathNextAfterViews"`
	PathNextAfter      string `json:"pathNextAfter"`
}

// PathViewsResp 是按路径的浏览量结果（键为 path）。
type PathViewsResp struct {
	From           string
	To             string
	Paths          map[string]PathCount
	VisitorsMetric string `json:"visitorsMetric,omitempty"`
}

// VitalsSummary 按 UTC 自然日统计，设备筛选与路径检索只影响路径排行与单站版本对照。
type VitalsSummary struct {
	From, To                 string
	Days                     int
	Path, Device             string
	Devices, Paths, Versions []VitalsRow
}

type VitalsRow struct {
	Device, Path, Version string
	FirstSeen, LastSeen   time.Time
	Samples               int64
	LCP, INP, CLS         VitalsMetric
}

// VitalsMetric 的 Samples 为零时 P75 无意义，不评级。LCP、INP 以毫秒计，CLS 为原始分数。
type VitalsMetric struct {
	Samples int64
	P75     float64
	Rating  string
	// 仅同路径、同设备的相邻版本都有样本且首次观测有先后时计算变化。
	Comparable bool
	Change     float64
}
