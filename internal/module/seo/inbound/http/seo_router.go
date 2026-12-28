package seohttp

import (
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

func setupSeoOpenAPI(api *web.Router, svc seoOpenAPIService) {
	if api == nil || svc == nil {
		return
	}
	h := &seoOpenAPIHandle{svc: svc}
	g := api.Group("/seo")
	g.GET("/research", h.Research).OpenAPI(web.APIMeta{Domain: "seo", ActingAsOnly: true, ActingAs: []web.APITarget{{Path: "/admin/traffic/keywords", Method: "GET"}}, Summary: "读取当前工程已有 DataForSEO 研究，默认最新完成批次，不发起付费请求", Query: seodto.OpenAPIResearchQuery{}, Resp: seodto.OpenAPIResearchResp{}})
	g.GET("/audit", h.Audit).OpenAPI(web.APIMeta{Domain: "seo", ActingAs: []web.APITarget{{Path: "/api/seo/audit", Method: "POST"}}, Summary: "获取工程索引收录、Sitemap 与抓取诊断", Query: seodto.OpenAPIAuditQuery{}})
	g.POST("/sitemap/sync", h.SyncSitemap).OpenAPI(web.APIMeta{Domain: "seo", ActingAs: []web.APITarget{{Path: "/admin/traffic/index/sitemap/sync", Method: "POST"}}, Summary: "提交同步 Sitemap URL（支持 ?dryRun=true）", Req: seodto.OpenAPISitemapSyncReq{}, SupportsDryRun: true, RequiresIdem: true})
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
	traffic := NewTrafficHandle(svc, sites)
	pages = pages.Scene("seo")
	writes := pages.Scene("seo.write")

	pages.GET("/traffic", mw.PageAuthz("/api/analytics/summary"), traffic.Page).Name("admin.seo.traffic")
	pages.GET("/traffic/kpis", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.KPIs).Fragment().Name("admin.seo.trafficKpis")
	pages.GET("/traffic/trend", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.Trend).Fragment().Name("admin.seo.trafficTrend")
	pages.GET("/traffic/pages-compare", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.PagesCompare).Fragment().Name("admin.seo.trafficPagesCompare")
	pages.GET("/traffic/top-queries", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopQueries).Fragment().Name("admin.seo.trafficTopQueries")
	pages.GET("/traffic/top-pages", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopPages).Fragment().Name("admin.seo.trafficTopPages")
	pages.GET("/traffic/landing", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.Landing).Fragment().Name("admin.seo.trafficLanding")
	pages.GET("/traffic/search", mw.PageAuthz("/api/analytics/summary"), traffic.SearchPage).Name("admin.seo.trafficSearch")
	pages.GET("/traffic/search/queries", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopQueries).Fragment().Name("admin.seo.trafficSearchQueries")
	pages.GET("/traffic/search/pages", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopPages).Fragment().Name("admin.seo.trafficSearchPages")
	pages.GET("/traffic/search/countries", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopCountries).Fragment().Name("admin.seo.trafficSearchCountries")
	pages.GET("/traffic/search/devices", mw.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopDevices).Fragment().Name("admin.seo.trafficSearchDevices")
	writes.POST("/traffic/sync", mw.CasbinMiddlewareForPath("/admin/traffic/sync"), traffic.Sync).Name("admin.seo.trafficSync")

	setupTrafficIndexRoutes(pages, svc, sites)
	setupTrafficReportRoutes(pages, svc)
	setupReportTaskRoutes(pages, svc)
	setupTrafficResearchRoutes(pages, svc)

	pages.GET("/system/google", mw.PageAuthz("/api/sysconfig/get"), h.GooglePage).Name("admin.seo.systemGoogle")
	writes.POST("/system/google/save", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.GoogleSave).Name("admin.seo.systemGoogleSave")
	pages.GET("/system/google/connect", mw.PageAuthzAs("/api/sysconfig/system/save", "POST"), h.GoogleConnect).Name("admin.seo.systemGoogleConnect")
	pages.GET("/system/google/callback", mw.PageAuthzAs("/api/sysconfig/system/save", "POST"), h.GoogleCallback).Name("admin.seo.systemGoogleCallback")
	writes.POST("/system/google/disconnect", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.GoogleDisconnect).Name("admin.seo.systemGoogleDisconnect")
	// 连通性自检复用保存策略：能改配置的人才有必要测它通不通，不新增权限码。
	pages.Fragment().POST("/system/google/test", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.GoogleTest).Name("admin.seo.systemGoogleTest")

	pages.GET("/system/dataforseo", mw.PageAuthz("/api/sysconfig/get"), h.DataForSEOPage).Name("admin.seo.systemDataforseo")
	writes.POST("/system/dataforseo/save", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.DataForSEOSave).Name("admin.seo.systemDataforseoSave")
	pages.Fragment().POST("/system/dataforseo/test", mw.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.DataForSEOTest).Name("admin.seo.systemDataforseoTest")

	pages.GET("/system/extensions", mw.PageAuthz("/api/sysconfig/get"), h.ExtensionsPage).Name("admin.seo.systemExtensions")

	mw.GuardFragment(pages.GET("/system/traffic-bindings", h.TrafficBindings).Fragment().Name("admin.seo.systemTrafficBindings"), "/api/sysconfig/get")
	mw.GuardFragment(writes.POST("/system/traffic-bindings/save", h.TrafficBindingsSave).Name("admin.seo.systemTrafficBindingsSave"), "/api/sysconfig/system/save")
}

// setupTrafficIndexRoutes 挂载索引收录、Sitemap 与抓取证据的读写入口。
func setupTrafficIndexRoutes(pages *web.Router, svc *seoservice.Service, sites projectcontract.SiteReader) {
	indexing := NewIndexingHandle(svc, sites)
	const analyticsSummaryAuthz = "/api/analytics/summary"
	writes := pages.Scene("seo.write")
	mw.GuardPage(pages.GET("/traffic/indexing", indexing.Page).Name("admin.seo.trafficIndexing"), analyticsSummaryAuthz)
	pages.GET("/traffic/index/snapshot-form", mw.CasbinMiddlewareForPathAs("/admin/traffic/index/snapshots", "POST"), mw.CasbinMiddlewareForPath(analyticsSummaryAuthz), indexing.IndexingForm).Fragment().Name("admin.seo.trafficIndexSnapshotForm")
	pages.GET("/traffic/index/crawl-form", mw.CasbinMiddlewareForPathAs("/admin/traffic/index/crawl", "POST"), mw.CasbinMiddlewareForPath(analyticsSummaryAuthz), indexing.IndexingForm).Fragment().Name("admin.seo.trafficIndexCrawlForm")
	mw.GuardFragment(pages.GET("/traffic/index/summary", indexing.Summary).Fragment().Name("admin.seo.trafficIndexSummary"), analyticsSummaryAuthz)
	mw.GuardFragment(pages.GET("/traffic/index/reasons", indexing.Reasons).Fragment().Name("admin.seo.trafficIndexReasons"), analyticsSummaryAuthz)
	mw.GuardFragment(pages.GET("/traffic/index/urls", indexing.URLs).Fragment().Name("admin.seo.trafficIndexUrls"), analyticsSummaryAuthz)
	mw.GuardFragment(pages.GET("/traffic/index/sitemap", indexing.Sitemap).Fragment().Name("admin.seo.trafficIndexSitemap"), analyticsSummaryAuthz)
	mw.GuardFragment(pages.GET("/traffic/index/crawl", indexing.CrawlPanel).Fragment().Name("admin.seo.trafficIndexCrawl"), analyticsSummaryAuthz)
	mw.GuardFragment(pages.GET("/traffic/index/crawl/evidence", indexing.CrawlEvidence).Fragment().Name("admin.seo.trafficIndexCrawlEvidence"), analyticsSummaryAuthz)
	writes.POST("/traffic/index/snapshots", mw.CasbinMiddlewareForPath("/admin/traffic/index/snapshots"), indexing.ImportSnapshot).Name("admin.seo.trafficIndexSnapshots")
	writes.POST("/traffic/index/sitemap/sync", mw.CasbinMiddlewareForPath("/admin/traffic/index/sitemap/sync"), indexing.SitemapSync).Name("admin.seo.trafficIndexSitemapSync")
	writes.POST("/traffic/index/crawl", mw.CasbinMiddlewareForPath("/admin/traffic/index/crawl"), indexing.StartCrawl).Name("admin.seo.trafficIndexCrawlSave")
	writes.POST("/traffic/index/crawl/cancel", mw.CasbinMiddlewareForPath("/admin/traffic/index/crawl/cancel"), indexing.CancelCrawl).Name("admin.seo.trafficIndexCrawlCancel")
}

// setupTrafficReportRoutes 挂载报告目录、运行与结果入口。
func setupTrafficReportRoutes(pages *web.Router, svc *seoservice.Service) {
	reports := NewReportHandle(svc)
	writes := pages.Scene("seo.write")
	readAuth := mw.CasbinMiddlewareForPath("/api/analytics/summary")
	pages.GET("/traffic/reports", mw.PageAuthz("/api/analytics/summary"), reports.Page).Name("admin.seo.trafficReports")
	writes.POST("/traffic/reports/run", mw.CasbinMiddlewareForPath("/admin/traffic/reports/run"), reports.Run).Name("admin.seo.trafficReportsRun")
	pages.GET("/traffic/report-runs", readAuth, reports.Detail).Fragment().Name("admin.seo.trafficReportRuns")
	writes.POST("/traffic/report-runs/cancel", mw.CasbinMiddlewareForPath("/admin/traffic/report-runs/cancel"), reports.Cancel).Name("admin.seo.trafficReportRunsCancel")
}

// setupReportTaskRoutes 挂载报告任务与审批入口。
func setupReportTaskRoutes(pages *web.Router, svc *seoservice.Service) {
	tasks := NewTaskHandle(svc)
	writes := pages.Scene("seo.write")
	pages.GET("/ai/tasks", mw.PageAuthz("/admin/ai/tasks"), tasks.Page).Name("admin.seo.aiTasks")
	pages.GET("/ai/tasks/detail", mw.PageAuthz("/admin/ai/tasks"), tasks.JobDetail).Name("admin.seo.aiTasksDetail")
	writes.POST("/ai/tasks/create", mw.CasbinMiddlewareForPath("/admin/ai/tasks/create"), tasks.CreateJob).Name("admin.seo.aiTasksCreate")
	writes.POST("/ai/tasks/control", mw.CasbinMiddlewareForPath("/admin/ai/tasks/control"), tasks.ControlJob).Name("admin.seo.aiTasksControl")
	writes.POST("/ai/tasks/budget", mw.CasbinMiddlewareForPath("/admin/ai/tasks/budget"), tasks.SaveBudget).Name("admin.seo.aiTasksBudget")
	writes.POST("/ai/tasks/from-report", mw.CasbinMiddlewareForPath("/admin/ai/tasks/from-report"), tasks.CreateFromReport).Name("admin.seo.aiTasksFromReport")
	writes.POST("/ai/tasks/done", mw.CasbinMiddlewareForPath("/admin/ai/tasks/done"), tasks.Done).Name("admin.seo.aiTasksDone")
	pages.GET("/ai/review", mw.PageAuthz("/admin/ai/review"), tasks.ReviewPage).Name("admin.seo.aiReview")
	writes.POST("/ai/review/approval", mw.CasbinMiddlewareForPath("/admin/ai/review/approval"), tasks.DecideApproval).Name("admin.seo.aiReviewApproval")
	writes.POST("/ai/review/verdict", mw.CasbinMiddlewareForPath("/admin/ai/review/verdict"), tasks.Verdict).Name("admin.seo.aiReviewVerdict")
}

// setupTrafficResearchRoutes 挂载关键词研究的只读拉取入口。
func setupTrafficResearchRoutes(pages *web.Router, svc *seoservice.Service) {
	research := NewResearchHandle(svc)
	pages.GET("/traffic/keywords", mw.PageAuthz("/admin/traffic/keywords"), research.Page).Name("admin.seo.trafficKeywords")
	pages.Scene("seo.write").POST("/traffic/keywords/run", mw.CasbinMiddlewareForPath("/admin/traffic/keywords/run"), mw.CasbinMiddlewareForPathAs("/admin/traffic/keywords", "GET"), research.Run).Fragment().Name("admin.seo.trafficKeywordsRun")
}
