package seohttp

import (
	"net/http"

	analyticscontract "go_wp/internal/module/analytics/contract"
	projectcontract "go_wp/internal/module/project/contract"
	seodto "go_wp/internal/module/seo/dto"
	seotasks "go_wp/internal/module/seo/inbound/tasks"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// SeoDeps 是 seo 模块构造与挂载所需的依赖。
type SeoDeps struct {
	Platform     *platform.Platform
	Projects     projectcontract.ProjectReader
	Sites        projectcontract.SiteReader
	CipherSecret string
	Analytics    analyticscontract.TrafficReader
}

// SeoModule 是 seo 模块的装配结果。
type SeoModule struct {
	Service *seoservice.Service

	platform *platform.Platform
	sites    projectcontract.SiteReader
}

// NewSeoModule 构造 SEO/流量服务。
func NewSeoModule(d SeoDeps) *SeoModule {
	svc := seoservice.NewService(d.Platform.DB, d.CipherSecret, d.Projects)
	svc.Link(seoservice.SeoLinkDeps{Analytics: d.Analytics})
	return &SeoModule{Service: svc, platform: d.Platform, sites: d.Sites}
}

// Setup 挂载 SEO/流量后台页面；P1 只有系统配置下的连接页。
func (m *SeoModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	setupSeoRoutes(m.platform.AdminPages, m.Service, m.sites)
	setupSeoOpenAPI(m.platform.OpenAPI, m.Service)
}

func setupSeoOpenAPI(api *web.Router, svc *seoservice.Service) {
	if api == nil || svc == nil {
		return
	}
	h := &seoOpenAPIHandle{svc: svc}
	g := api.Group("/seo")
	g.GET("/audit", h.Audit).OpenAPI(web.APIMeta{Domain: "seo", Summary: "获取工程索引收录、Sitemap 与抓取诊断", Query: seodto.OpenAPIAuditQuery{}})
	g.POST("/sitemap/sync", h.SyncSitemap).OpenAPI(web.APIMeta{Domain: "seo", Summary: "提交同步 Sitemap URL（支持 ?dryRun=true）", Req: seodto.OpenAPISitemapSyncReq{}, SupportsDryRun: true, RequiresIdem: true})
}

// Tasks 交出流量同步的后台循环。
func (m *SeoModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil {
		return nil
	}
	return seotasks.Tasks(m.Service)
}

// setupSeoRoutes 只由 Setup 调用；页面鉴权复用系统配置的读/写策略对象。
func setupSeoRoutes(pages *web.Router, svc *seoservice.Service, sites projectcontract.SiteReader) {
	if pages == nil {
		return
	}
	h := NewSettingsHandle(svc)
	traffic := NewTrafficHandle(svc)
	traffic.SetSites(sites)

	pages.GET("/traffic", mw.PageAuthz("/api/analytics/summary"), traffic.Page).Name("admin.seo.traffic")
	pages.Group("").Fragment().GET("/traffic/kpis", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.KPIs).Name("admin.seo.trafficKpis")
	pages.Group("").Fragment().GET("/traffic/trend", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.Trend).Name("admin.seo.trafficTrend")
	pages.Group("").Fragment().GET("/traffic/pages-compare", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.PagesCompare).Name("admin.seo.trafficPagesCompare")
	pages.Group("").Fragment().GET("/traffic/top-queries", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopQueries).Name("admin.seo.trafficTopQueries")
	pages.Group("").Fragment().GET("/traffic/top-pages", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopPages).Name("admin.seo.trafficTopPages")
	pages.Group("").Fragment().GET("/traffic/landing", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.Landing).Name("admin.seo.trafficLanding")
	pages.GET("/traffic/search", mw.PageAuthz("/api/analytics/summary"), traffic.SearchPage).Name("admin.seo.trafficSearch")
	pages.Group("").Fragment().GET("/traffic/search/queries", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopQueries).Name("admin.seo.trafficSearchQueries")
	pages.Group("").Fragment().GET("/traffic/search/pages", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopPages).Name("admin.seo.trafficSearchPages")
	pages.Group("").Fragment().GET("/traffic/search/countries", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopCountries).Name("admin.seo.trafficSearchCountries")
	pages.Group("").Fragment().GET("/traffic/search/devices", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopDevices).Name("admin.seo.trafficSearchDevices")
	pages.Group("").Fragment().POST("/traffic/sync", mw.CasbinMiddlewareForPath("/admin/traffic/sync"), traffic.Sync).Name("admin.seo.trafficSync")

	setupTrafficIndexRoutes(pages, svc, sites)
	setupTrafficReportRoutes(pages, svc)
	setupReportTaskRoutes(pages, svc)
	setupTrafficResearchRoutes(pages, svc)

	pages.GET("/system/google", mw.PageAuthz("/api/sysconfig/get"), h.GooglePage).Name("admin.seo.systemGoogle")
	pages.Group("").Fragment().POST("/system/google/save", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.GoogleSave).Name("admin.seo.systemGoogleSave")
	pages.GET("/system/google/connect", mw.PageAuthz("/api/sysconfig/get"), h.GoogleConnect).Name("admin.seo.systemGoogleConnect")
	pages.GET("/system/google/callback", mw.PageAuthz("/api/sysconfig/get"), h.GoogleCallback).Name("admin.seo.systemGoogleCallback")
	pages.Group("").Fragment().POST("/system/google/disconnect", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.GoogleDisconnect).Name("admin.seo.systemGoogleDisconnect")
	// 连通性自检复用保存策略：能改配置的人才有必要测它通不通，不新增权限码。
	pages.Group("").Fragment().POST("/system/google/test", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.GoogleTest).Name("admin.seo.systemGoogleTest")

	pages.GET("/system/dataforseo", mw.PageAuthz("/api/sysconfig/get"), h.DataForSEOPage).Name("admin.seo.systemDataforseo")
	pages.Group("").Fragment().POST("/system/dataforseo/save", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.DataForSEOSave).Name("admin.seo.systemDataforseoSave")
	pages.Group("").Fragment().POST("/system/dataforseo/test", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.DataForSEOTest).Name("admin.seo.systemDataforseoTest")

	pages.GET("/system/extensions", mw.PageAuthz("/api/sysconfig/get"), h.ExtensionsPage).Name("admin.seo.systemExtensions")

	const (
		sysconfigReadAuthz = "/api/sysconfig/get"
		sysconfigSaveAuthz = "/api/sysconfig/system/save"
	)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/system/traffic-bindings", sysconfigReadAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodPost, "/admin/system/traffic-bindings/save", sysconfigSaveAuthz, http.MethodPost)
	pages.Group("").Fragment().GET("/system/traffic-bindings", mw.CasbinMiddlewareForPath(sysconfigReadAuthz), h.TrafficBindings).Name("admin.seo.systemTrafficBindings")
	pages.Group("").Fragment().POST("/system/traffic-bindings/save", mw.CasbinMiddlewareForPath(sysconfigSaveAuthz), h.TrafficBindingsSave).Name("admin.seo.systemTrafficBindingsSave")
}

// setupTrafficIndexRoutes 挂载索引收录、Sitemap 与抓取证据的读写入口。
func setupTrafficIndexRoutes(pages *web.Router, svc *seoservice.Service, sites projectcontract.SiteReader) {
	indexing := NewIndexingHandle(svc, sites)
	const analyticsSummaryAuthz = "/api/analytics/summary"
	readAuth := mw.CasbinMiddlewareForPath(analyticsSummaryAuthz)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/indexing", analyticsSummaryAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/snapshot-form", analyticsSummaryAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/crawl-form", analyticsSummaryAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/summary", analyticsSummaryAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/reasons", analyticsSummaryAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/urls", analyticsSummaryAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/sitemap", analyticsSummaryAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/crawl", analyticsSummaryAuthz, http.MethodGet)
	mw.RegisterRouteAuthz(http.MethodGet, "/admin/traffic/index/crawl/evidence", analyticsSummaryAuthz, http.MethodGet)
	pages.GET("/traffic/indexing", mw.PageAuthz(analyticsSummaryAuthz), indexing.Page).Name("admin.seo.trafficIndexing")
	pages.Group("").Fragment().GET("/traffic/index/snapshot-form", readAuth, indexing.SnapshotForm).Name("admin.seo.trafficIndexSnapshotForm")
	pages.Group("").Fragment().GET("/traffic/index/crawl-form", readAuth, indexing.CrawlForm).Name("admin.seo.trafficIndexCrawlForm")
	pages.Group("").Fragment().GET("/traffic/index/summary", readAuth, indexing.Summary).Name("admin.seo.trafficIndexSummary")
	pages.Group("").Fragment().GET("/traffic/index/reasons", readAuth, indexing.Reasons).Name("admin.seo.trafficIndexReasons")
	pages.Group("").Fragment().GET("/traffic/index/urls", readAuth, indexing.URLs).Name("admin.seo.trafficIndexUrls")
	pages.Group("").Fragment().GET("/traffic/index/sitemap", readAuth, indexing.Sitemap).Name("admin.seo.trafficIndexSitemap")
	pages.Group("").Fragment().GET("/traffic/index/crawl", readAuth, indexing.CrawlPanel).Name("admin.seo.trafficIndexCrawl")
	pages.Group("").Fragment().GET("/traffic/index/crawl/evidence", readAuth, indexing.CrawlEvidence).Name("admin.seo.trafficIndexCrawlEvidence")
	pages.Group("").Fragment().POST("/traffic/index/snapshots", mw.CasbinMiddlewareForPath("/admin/traffic/index/snapshots"), indexing.ImportSnapshot).Name("admin.seo.trafficIndexSnapshots")
	pages.Group("").Fragment().POST("/traffic/index/sitemap/sync", mw.CasbinMiddlewareForPath("/admin/traffic/index/sitemap/sync"), indexing.SitemapSync).Name("admin.seo.trafficIndexSitemapSync")
	pages.Group("").Fragment().POST("/traffic/index/crawl", mw.CasbinMiddlewareForPath("/admin/traffic/index/crawl"), indexing.StartCrawl).Name("admin.seo.trafficIndexCrawlSave")
	pages.Group("").Fragment().POST("/traffic/index/crawl/cancel", mw.CasbinMiddlewareForPath("/admin/traffic/index/crawl/cancel"), indexing.CancelCrawl).Name("admin.seo.trafficIndexCrawlCancel")
}

// setupTrafficReportRoutes 挂载报告目录、运行与结果入口。
func setupTrafficReportRoutes(pages *web.Router, svc *seoservice.Service) {
	reports := NewReportHandle(svc)
	readAuth := mw.CasbinMiddlewareForPath("/api/analytics/summary")
	pages.GET("/traffic/reports", mw.PageAuthz("/api/analytics/summary"), reports.Page).Name("admin.seo.trafficReports")
	pages.Group("").Fragment().POST("/traffic/reports/run", mw.CasbinMiddlewareForPath("/admin/traffic/reports/run"), reports.Run).Name("admin.seo.trafficReportsRun")
	pages.Group("").Fragment().GET("/traffic/report-runs", readAuth, reports.Detail).Name("admin.seo.trafficReportRuns")
	pages.Group("").Fragment().POST("/traffic/report-runs/cancel", mw.CasbinMiddlewareForPath("/admin/traffic/report-runs/cancel"), reports.Cancel).Name("admin.seo.trafficReportRunsCancel")
}

// setupReportTaskRoutes 挂载报告任务与审批入口。
func setupReportTaskRoutes(pages *web.Router, svc *seoservice.Service) {
	tasks := NewTaskHandle(svc)
	pages.GET("/ai/tasks", mw.PageAuthz("/admin/ai/tasks"), tasks.Page).Name("admin.seo.aiTasks")
	pages.GET("/ai/tasks/detail", mw.PageAuthz("/admin/ai/tasks"), tasks.JobDetail).Name("admin.seo.aiTasksDetail")
	pages.Group("").Fragment().POST("/ai/tasks/create", mw.CasbinMiddlewareForPath("/admin/ai/tasks/create"), tasks.CreateJob).Name("admin.seo.aiTasksCreate")
	pages.Group("").Fragment().POST("/ai/tasks/control", mw.CasbinMiddlewareForPath("/admin/ai/tasks/control"), tasks.ControlJob).Name("admin.seo.aiTasksControl")
	pages.Group("").Fragment().POST("/ai/tasks/budget", mw.CasbinMiddlewareForPath("/admin/ai/tasks/budget"), tasks.SaveBudget).Name("admin.seo.aiTasksBudget")
	pages.Group("").Fragment().POST("/ai/tasks/from-report", mw.CasbinMiddlewareForPath("/admin/ai/tasks/from-report"), tasks.CreateFromReport).Name("admin.seo.aiTasksFromReport")
	pages.Group("").Fragment().POST("/ai/tasks/done", mw.CasbinMiddlewareForPath("/admin/ai/tasks/done"), tasks.Done).Name("admin.seo.aiTasksDone")
	pages.GET("/ai/review", mw.PageAuthz("/admin/ai/review"), tasks.ReviewPage).Name("admin.seo.aiReview")
	pages.Group("").Fragment().POST("/ai/review/approval", mw.CasbinMiddlewareForPath("/admin/ai/review/approval"), tasks.DecideApproval).Name("admin.seo.aiReviewApproval")
	pages.Group("").Fragment().POST("/ai/review/verdict", mw.CasbinMiddlewareForPath("/admin/ai/review/verdict"), tasks.Verdict).Name("admin.seo.aiReviewVerdict")
}

// setupTrafficResearchRoutes 挂载关键词研究的只读拉取入口。
func setupTrafficResearchRoutes(pages *web.Router, svc *seoservice.Service) {
	research := NewResearchHandle(svc)
	pages.GET("/traffic/keywords", mw.PageAuthz("/admin/traffic/keywords"), research.Page).Name("admin.seo.trafficKeywords")
	pages.Group("").Fragment().POST("/traffic/keywords/run", mw.CasbinMiddlewareForPath("/admin/traffic/keywords/run"), research.Run).Name("admin.seo.trafficKeywordsRun")
}
