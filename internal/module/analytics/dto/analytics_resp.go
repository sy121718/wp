package analyticsdto

import "time"

const (
	SourceDetail = "detail"

	SourceSummary = "summary"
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

	PathNextAfterViews int64  `json:"pathNextAfterViews"`
	PathNextAfter      string `json:"pathNextAfter"`
}

// PathViewsResp 是按路径的浏览量结果（键为 path）。
type PathViewsResp struct {
	From  string
	To    string
	Paths map[string]PathCount
}
