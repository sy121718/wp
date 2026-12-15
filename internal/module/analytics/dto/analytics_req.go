package analyticsdto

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
	// 仅流量总览需要最近会话，不向外部查询参数开放。
	IncludeTrails bool   `form:"-" json:"-"`
	ProjectID     string `form:"projectId" json:"projectId"`

	From string `form:"from" json:"from"`

	To string `form:"to" json:"to"`

	PathPage int `form:"pathPage" json:"pathPage"`

	PathLimit int `form:"pathLimit" json:"pathLimit"`

	PathAfterViews int64  `form:"pathAfterViews" json:"pathAfterViews"`
	PathAfter      string `form:"pathAfter" json:"pathAfter"`

	RankLimit int `form:"rankLimit" json:"rankLimit"`

	Granularity string `form:"granularity" json:"granularity"`
}

// PathViewsReq 是按路径集合查浏览量（PV/UV）的请求。
type PathViewsReq struct {
	ProjectID string
	Paths     []string
	From      string
	To        string
}
