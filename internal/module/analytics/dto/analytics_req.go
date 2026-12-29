package analyticsdto

// SEOPageQuery 是 SEO 控制台的查询串。
type SEOPageQuery struct {
	Project string `form:"project"`
}

type CollectReq struct {
	Kind    string
	ViewID  string
	Version string
	Seq     string
	LCP     string
	INP     string
	CLS     string

	ProjectID string
	SiteID    string

	Path string

	Lang string

	Referrer string

	Session string

	Visitor string

	IP string

	UserAgent string
}

type SummaryReq struct {
	// 仅供控制台性能页使用，绕过常规流量统计。
	VitalsOnly   bool   `form:"-" json:"-"`
	VitalsDevice string `form:"-" json:"-"`
	VitalsPath   string `form:"-" json:"-"`
	// 仅流量总览需要最近会话，不向外部查询参数开放。
	IncludeTrails bool `form:"-" json:"-"`
	// SkipBreakdown / SkipPaths 供工作台总览等内部调用跳过不需要的维度与路径排行扫描。
	SkipBreakdown bool   `form:"-" json:"-"`
	SkipPaths     bool   `form:"-" json:"-"`
	ProjectID     string `form:"projectId" json:"projectId"`
	// SiteID 可选：为空查询全工程（page_views_daily 去重 UV）；非空精确查询单站（site_page_views_daily）。
	SiteID string `form:"siteId" json:"siteId"`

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
