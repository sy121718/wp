package seodto

import (
	analyticscontract "go_wp/internal/module/analytics/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

// GoogleSettingsPageResp 是「Google 授权」页的视图事实；密钥只回是否已配置。
type GoogleSettingsPageResp struct {
	ClientID string
	// CallbackURI 是需要在 Google 控制台登记的回调地址（由 handler 按当前请求拼好后注入）。
	CallbackURI string
	HasSecret   bool
	Status      string
	Configured  bool
	Connected   bool
	Projects    []ProjectOption
	Selected    string
	Bindings    TrafficBindingsFacts
}

// DataForSEOSettingsPageResp 是「DataForSEO」页的视图事实。
type DataForSEOSettingsPageResp struct {
	Login      string
	HasSecret  bool
	Status     string
	Configured bool
}

// ExtensionRow 是一行数据库扩展能力。
type ExtensionRow struct {
	Name      string
	Installed string
	Available string
	Enabled   bool
}

// ExtensionsPageResp 是「数据库扩展」页的视图事实。
type ExtensionsPageResp struct {
	Rows         []ExtensionRow
	Enhanced     bool
	InstallCmd   string
	CheckCommand string
}

// PropertyOption 是可绑定属性选项。
type PropertyOption struct {
	ID    string
	Label string
}

// TrafficBindingRow 是工程已保存的绑定事实。
type TrafficBindingRow struct {
	Provider   string
	Property   string
	Status     string
	LastSyncAt string
	SyncError  string
}

// ProjectOption 是工程选择项。
type ProjectOption struct {
	ID   string
	Name string
}

// SitePathRow 是本站检测访问的路径明细行。
type SitePathRow struct {
	Path     string
	Views    int64
	Visitors int64
}

// SiteRankRow 是本站检测访问的维度排行（来源域 / 设备分类 / 语言）。
type SiteRankRow struct {
	Value    string
	Views    int64
	Visitors int64
}

// TrafficPageResp 是流量总览页壳及底部细分维度面板的数据。
type TrafficPageResp struct {
	Vitals               analyticscontract.VitalsSummary
	Projects             []ProjectOption
	Sites                []projectcontract.SiteResp
	Selected             string
	SelectedSiteID       string
	Days                 int
	GSCBound             bool
	GA4Bound             bool
	GoogleBound          bool
	ViewMode             string
	RangeFrom            string
	RangeTo              string
	SiteTotal            int64
	SiteVisitors         int64
	PathTotal            int64
	Paths                []SitePathRow
	Trails               []analyticscontract.SessionTrail
	Referrers            []SiteRankRow
	UAClasses            []SiteRankRow
	Langs                []SiteRankRow
	RankLimit            int
	BreakdownUnavailable bool
	Pagination           pagination.Page
	TopQueries           []TrafficTopRow
	// 首屏区块随页面一起渲染：此前走 hx-trigger=load，占位高度与内容高度差
	// 把下方列表整体推下去（实测 CLS 0.1134）。片段接口保留，供独立刷新与测试使用。
	KPI          *TrafficKPIResp
	Trend        *TrafficTrendResp
	PagesCompare *TrafficPageCompareResp
	// 搜索表现页的四个维度排行同样随页面渲染（原先四个 hx-trigger=load 卡片，
	// 占位→内容的高度差把下方网格撑开，实测 CLS 0.0416）。
	TopByQuery   *TrafficTopResp
	TopByPage    *TrafficTopResp
	TopByCountry *TrafficTopResp
	TopByDevice  *TrafficTopResp
}

// Paging 返回路径分页事实。
func (v *TrafficPageResp) Paging() pagination.Page {
	return v.Pagination
}

// TrafficHealthFact 是推导出的站点流量健康度事实（0-100 分与结构化信号码）。
type TrafficHealthFact struct {
	Known   bool
	Score   int
	Grade   string
	Factors []string
}

// TrafficCompareFact 是本站检测访问与 Google 侧的跨源对照事实。
type TrafficCompareFact struct {
	HasSiteVsGA4      bool
	ViewsDiff         int64
	SiteToGA4Ratio    float64
	HasSearchShare    bool
	ClickVisitorShare float64
}

// DeltaFact 是指标相对上一周期的变化值（百分比或排名提升位数）；Valid 为假表示无上一周期基数。
type DeltaFact struct {
	Valid bool
	Value float64
}

// TrafficKPI 是一次对齐区间的双源合计与上一周期环比事实。
type TrafficKPI struct {
	RangeStart  string
	RangeEnd    string
	PrevStart   string
	PrevEnd     string
	HasRecent   bool
	RecentStart string
	RecentEnd   string
	RecentViews int64
	RecentUV    int64

	HasSite           bool
	SiteViews         int64
	PrevSiteViews     int64
	SiteViewsDelta    DeltaFact
	SiteVisitors      int64
	PrevSiteVisitors  int64
	SiteVisitorsDelta DeltaFact
	SitePathTotal     int64

	GSCBound           bool
	HasGSC             bool
	GSCClicks          float64
	PrevGSCClicks      float64
	GSCClicksDelta     DeltaFact
	GSCImpressions     float64
	PrevGSCImpressions float64
	GSCImprDelta       DeltaFact
	GSCCTR             float64
	PrevGSCCTR         float64
	GSCCTRDelta        DeltaFact
	GSCPosition        float64
	PrevGSCPosition    float64
	GSCPositionDelta   DeltaFact

	GA4Bound         bool
	HasGA4           bool
	GA4Sessions      float64
	PrevGA4Sessions  float64
	GA4SessionsDelta DeltaFact
	GA4Users         float64
	PrevGA4Users     float64
	GA4UsersDelta    DeltaFact
	GA4Views         float64
	GA4Engaged       float64
	GA4KeyEvents     float64
}

// TrafficSyncFact 是同步状态事实。
type TrafficSyncFact = TrafficBindingRow

// TrafficKPISparks 是流量总览 KPI 卡片的每日迷你趋势序列（与当前统计区间同源）。
type TrafficKPISparks struct {
	SiteViews      []int64
	SiteVisitors   []int64
	GSCClicks      []float64
	GSCImpressions []float64
	GA4Sessions    []float64
	GA4Users       []float64
}

// TrafficKPIResp 是 KPI 与双源对比区块数据。
type TrafficKPIResp struct {
	Metrics         TrafficKPI
	Spark           TrafficKPISparks
	Health          TrafficHealthFact
	Compare         TrafficCompareFact
	GoogleConnected bool
	Sync            []TrafficSyncFact
}

// TrafficTrendPoint 是同轴每日对比的一天；GSCReady/GA4Ready 为假表示外部源未出数或未接入。
type TrafficTrendPoint struct {
	Day            string
	HasSite        bool
	SiteViews      int64
	SiteVisitors   int64
	GSCReady       bool
	GSCClicks      float64
	GSCImpressions float64
	GA4Ready       bool
	GA4Sessions    float64
	GA4Users       float64
}

// TrafficTrendResp 是趋势区块数据。
type TrafficTrendResp struct {
	Points    []TrafficTrendPoint
	TrendBars []utils.BarChartPoint
	HasSite   bool
	GSCBound  bool
	GA4Bound  bool
}

// TrafficTopRow 是查询/页面排行的一行。
type TrafficTopRow struct {
	Key         string
	Clicks      float64
	Impressions float64
	CTR         float64
	Position    float64
}

// TrafficTopResp 是查询/页面/国家/设备排行区块数据。
type TrafficTopResp struct {
	Kind string
	Rows []TrafficTopRow
}

// TrafficLandingRow 是落地页排行的一行。
type TrafficLandingRow struct {
	Key       string
	Sessions  float64
	Users     float64
	Engaged   float64
	KeyEvents float64
}

// TrafficLandingResp 是落地页排行区块数据。
type TrafficLandingResp struct {
	Rows []TrafficLandingRow
}

// TrafficPageCompareRow 是单页「本站访问 vs GSC 搜索 vs GA4 落地页」归一化对照行。
type TrafficPageCompareRow struct {
	Path           string
	HasSite        bool
	SiteViews      int64
	SiteVisitors   int64
	HasGSC         bool
	GSCClicks      float64
	GSCImpressions float64
	GSCCTR         float64
	GSCPosition    float64
	HasGA4         bool
	GA4Sessions    float64
	GA4Users       float64
	GA4KeyEvents   float64
}

// TrafficPageCompareResp 是页面级流量对照表区块数据。
type TrafficPageCompareResp struct {
	Rows     []TrafficPageCompareRow
	HasSite  bool
	GSCBound bool
	GA4Bound bool
}

// TrafficBindingsFacts 是站点设置里「流量绑定」片段的数据事实。
type TrafficBindingsFacts struct {
	ProjectID       string
	InstanceID      string
	GSCProperty     string
	GA4Property     string
	GSCOptions      []PropertyOption
	GA4Options      []PropertyOption
	GoogleConnected bool
	PropsLoadFailed bool
}

// IndexingPageResp 是索引收录页壳的数据。
type IndexingPageResp struct {
	Projects       []ProjectOption
	Selected       string
	Sites          []projectcontract.SiteResp
	SelectedSiteID string
	Run            int64
	// 概览页签的摘要与原因分布随页面一起渲染：原先两个 hx-trigger=load 区块晚到，
	// 把下方内容整体推走（实测 CLS 0.039）。Sitemap 是栈内最后一块，继续懒加载不产生位移。
	Summary *IndexSummaryResp
	Reasons *IndexReasonsResp
}

// IndexSummaryResp 是最近一份收录快照的摘要；没有快照时 HasSnapshot=false，
// 所有计数保持零值但不代表“0 条收录”。
type IndexSummaryResp struct {
	HasSnapshot bool
	ReportDate  string
	ObservedAt  string
	Source      string
	Indexed     int
	NotIndexed  int
	Total       int
	URLCount    int64
}

// IndexReasonRow 是未收录原因的一行。
type IndexReasonRow struct {
	Reason string
	Count  int
	Share  float64
}

// IndexReasonsResp 是原因分布区块的数据。
type IndexReasonsResp struct {
	ProjectID   string
	HasSnapshot bool
	Rows        []IndexReasonRow
	Total       int
}

// IndexURLRow 是原因下钻的一条 URL 证据。
type IndexURLRow struct {
	URL         string
	State       string
	Reason      string
	LastCrawled string
}

// IndexURLsResp 是 URL 下钻区块的数据。
type IndexURLsResp struct {
	HasSnapshot bool
	SnapshotID  int64
	Reason      string
	Rows        []IndexURLRow
	Total       int64
	Pagination  pagination.Page
}

// SitemapURLRow 是 Sitemap URL 列表的一行。
type SitemapURLRow struct {
	URL     string
	Lastmod string
}

// SitemapPanelResp 是 Sitemap 区块数据；空 Sitemap 仍保留同步批次。
type SitemapPanelResp struct {
	ProjectID  string
	SiteID     string
	HasSync    bool
	Source     string
	Status     string
	Error      string
	ObservedAt string
	URLCount   int
	Shown      int
	URLs       []SitemapURLRow
}

// CrawlRunRow 是一次抓取批次的展示事实。
type CrawlRunRow struct {
	CanCancel     bool `json:"-"`
	ID            int64
	Status        string
	StartURL      string
	PagesFetched  int
	FindingsCount int
	StartedAt     string
	FinishedAt    string
	Error         string
}

// CrawlFindingRow 是一条规则命中证据。
type CrawlFindingRow struct {
	RuleID   string
	Category string
	Severity string
	URL      string
	Detail   string
}

// CrawlResponseRow 是抓取最终响应的可见证据，缓存字段只保留已识别的指令和状态。
type CrawlResponseRow struct {
	FinalURL      string
	HTTPS         bool
	StatusCode    int
	ResponseMS    int64
	CacheControl  string
	CFCacheStatus string
	XCache        string
}

type CrawlCacheSummary struct {
	Hits, Misses, Excluded int
	Rate                   string
	HitMS, MissMS          int64
}

// CrawlPanelResp 是抓取批次与规则证据区块的数据。
type CrawlPanelResp struct {
	ProjectID    string
	Runs         []CrawlRunRow
	HasRun       bool
	SelectedRun  CrawlRunRow
	Findings     []CrawlFindingRow
	HasFindings  bool
	Responses    []CrawlResponseRow `json:"-"`
	CacheSummary CrawlCacheSummary  `json:"-"`
	Running      bool
}

// OpenAPIAuditResp 是 Open API v1 站点 SEO 与收录诊断汇总响应。
type OpenAPIAuditResp struct {
	ProjectID string            `json:"projectId"`
	Indexing  *IndexSummaryResp `json:"indexing"`
	Sitemap   *SitemapPanelResp `json:"sitemap"`
	Crawl     *CrawlPanelResp   `json:"crawl"`
}
