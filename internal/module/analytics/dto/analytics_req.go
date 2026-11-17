package analyticsdto

// AnalyticsPageQuery 是访问统计页的查询串。
//
// Page / Limit 用字符串承接：非法或缺失由页面统一回落到默认分页，不因一个坏参数拒绝整页。
type AnalyticsPageQuery struct {
	View    string `form:"view"`
	Project string `form:"project"`
	From    string `form:"from"`
	To      string `form:"to"`
	Page    string `form:"page"`
	Limit   string `form:"limit"`
}

// SEOPageQuery 是 SEO 控制台的查询串。
type SEOPageQuery struct {
	Project string `form:"project"`
}

type CollectReq struct {
	ProjectID string

	Path string

	Lang string

	Referrer string

	Session string

	Visitor string

	IP string

	UserAgent string
}

type SummaryReq struct {
	ProjectID string `form:"projectId" json:"projectId"`

	From string `form:"from" json:"from"`

	To string `form:"to" json:"to"`

	PathPage int `form:"pathPage" json:"pathPage"`

	PathLimit int `form:"pathLimit" json:"pathLimit"`

	PathAfterViews int64  `form:"pathAfterViews" json:"pathAfterViews"`
	PathAfter      string `form:"pathAfter" json:"pathAfter"`

	RankLimit int `form:"rankLimit" json:"rankLimit"`

	Granularity string `form:"granularity" json:"granularity"`
}
