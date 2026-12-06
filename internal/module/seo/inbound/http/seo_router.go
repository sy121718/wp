package seohttp

import (
	"go_wp/internal/middleware/builtin"
	analyticscontract "go_wp/internal/module/analytics/contract"
	projectcontract "go_wp/internal/module/project/contract"
	seotasks "go_wp/internal/module/seo/inbound/tasks"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// SeoDeps 是 seo 模块构造与挂载所需的依赖。
type SeoDeps struct {
	Platform     *platform.Platform
	Projects     projectcontract.ProjectReader
	CipherSecret string
	Analytics    analyticscontract.TrafficReader
}

// SeoModule 是 seo 模块的装配结果。
type SeoModule struct {
	Service *seoservice.Service

	platform *platform.Platform
}

// NewSeoModule 构造 SEO/流量服务。
func NewSeoModule(d SeoDeps) *SeoModule {
	svc := seoservice.NewService(d.Platform.DB, d.CipherSecret, d.Projects)
	svc.SetAnalytics(d.Analytics)
	return &SeoModule{Service: svc, platform: d.Platform}
}

// Setup 挂载 SEO/流量后台页面；P1 只有系统配置下的连接页。
func (m *SeoModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	setupSeoRoutes(m.platform.AdminPages, m.Service)
}

// Tasks 交出流量同步的后台循环。
func (m *SeoModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil {
		return nil
	}
	return seotasks.Tasks(m.Service)
}

// setupSeoRoutes 只由 Setup 调用；页面鉴权复用系统配置的读/写策略对象。
func setupSeoRoutes(pages *web.Router, svc *seoservice.Service) {
	if pages == nil {
		return
	}
	h := NewSettingsHandle(svc)
	traffic := NewTrafficHandle(svc)

	pages.GET("/traffic", mw.PageAuthz("/api/analytics/summary"), traffic.Page)
	pages.GET("/traffic/kpis", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.KPIs)
	pages.GET("/traffic/trend", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.Trend)
	pages.GET("/traffic/pages-compare", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.PagesCompare)
	pages.GET("/traffic/top-queries", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopQueries)
	pages.GET("/traffic/top-pages", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopPages)
	pages.GET("/traffic/landing", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.Landing)
	pages.GET("/traffic/search", mw.PageAuthz("/api/analytics/summary"), traffic.SearchPage)
	pages.GET("/traffic/search/queries", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopQueries)
	pages.GET("/traffic/search/pages", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopPages)
	pages.GET("/traffic/search/countries", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopCountries)
	pages.GET("/traffic/search/devices", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/analytics/summary"), traffic.TopDevices)
	pages.POST("/traffic/sync", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/traffic/sync"), traffic.Sync)

	setupTrafficIndexRoutes(pages, svc)
	setupTrafficReportRoutes(pages, svc)
	setupReportTaskRoutes(pages, svc)
	setupTrafficResearchRoutes(pages, svc)

	pages.GET("/system/google", mw.PageAuthz("/api/sysconfig/get"), h.GooglePage)
	pages.POST("/system/google/save", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.GoogleSave)
	pages.GET("/system/google/connect", mw.PageAuthz("/api/sysconfig/get"), h.GoogleConnect)
	pages.GET("/system/google/callback", mw.PageAuthz("/api/sysconfig/get"), h.GoogleCallback)
	pages.POST("/system/google/disconnect", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.GoogleDisconnect)

	pages.GET("/system/dataforseo", mw.PageAuthz("/api/sysconfig/get"), h.DataForSEOPage)
	pages.POST("/system/dataforseo/save", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.DataForSEOSave)

	pages.GET("/system/extensions", mw.PageAuthz("/api/sysconfig/get"), h.ExtensionsPage)

	pages.GET("/system/traffic-bindings", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/sysconfig/get"), h.TrafficBindings)
	pages.POST("/system/traffic-bindings/save", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/api/sysconfig/system/save"), h.TrafficBindingsSave)
}

// setupTrafficIndexRoutes 挂载索引收录、Sitemap 与抓取证据的读写入口。
func setupTrafficIndexRoutes(pages *web.Router, svc *seoservice.Service) {
	indexing := NewIndexingHandle(svc)
	readAuth := builtin.CasbinMiddlewareForPath("/api/analytics/summary")
	pages.GET("/traffic/indexing", mw.PageAuthz("/api/analytics/summary"), indexing.Page)
	pages.GET("/traffic/index/summary", view.HTMLFragment, readAuth, indexing.Summary)
	pages.GET("/traffic/index/reasons", view.HTMLFragment, readAuth, indexing.Reasons)
	pages.GET("/traffic/index/urls", view.HTMLFragment, readAuth, indexing.URLs)
	pages.GET("/traffic/index/sitemap", view.HTMLFragment, readAuth, indexing.Sitemap)
	pages.GET("/traffic/index/crawl", view.HTMLFragment, readAuth, indexing.CrawlPanel)
	pages.GET("/traffic/index/crawl/evidence", view.HTMLFragment, readAuth, indexing.CrawlEvidence)
	pages.POST("/traffic/index/snapshots", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/traffic/index/snapshots"), indexing.ImportSnapshot)
	pages.POST("/traffic/index/sitemap/sync", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/traffic/index/sitemap/sync"), indexing.SitemapSync)
	pages.POST("/traffic/index/crawl", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/traffic/index/crawl"), indexing.StartCrawl)
	pages.POST("/traffic/index/crawl/cancel", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/traffic/index/crawl/cancel"), indexing.CancelCrawl)
}

// setupTrafficReportRoutes 挂载报告目录、运行与结果入口。
func setupTrafficReportRoutes(pages *web.Router, svc *seoservice.Service) {
	reports := NewReportHandle(svc)
	readAuth := builtin.CasbinMiddlewareForPath("/api/analytics/summary")
	pages.GET("/traffic/reports", mw.PageAuthz("/api/analytics/summary"), reports.Page)
	pages.POST("/traffic/reports/run", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/traffic/reports/run"), reports.Run)
	pages.GET("/traffic/report-runs", view.HTMLFragment, readAuth, reports.Detail)
	pages.POST("/traffic/report-runs/cancel", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/traffic/report-runs/cancel"), reports.Cancel)
}

// setupReportTaskRoutes 挂载报告任务与审批入口。
func setupReportTaskRoutes(pages *web.Router, svc *seoservice.Service) {
	tasks := NewTaskHandle(svc)
	pages.GET("/ai/tasks", mw.PageAuthz("/admin/ai/tasks"), tasks.Page)
	pages.GET("/ai/tasks/detail", mw.PageAuthz("/admin/ai/tasks"), tasks.JobDetail)
	pages.POST("/ai/tasks/create", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/tasks/create"), tasks.CreateJob)
	pages.POST("/ai/tasks/control", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/tasks/control"), tasks.ControlJob)
	pages.POST("/ai/tasks/budget", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/tasks/budget"), tasks.SaveBudget)
	pages.POST("/ai/tasks/from-report", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/tasks/from-report"), tasks.CreateFromReport)
	pages.POST("/ai/tasks/done", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/tasks/done"), tasks.Done)
	pages.GET("/ai/review", mw.PageAuthz("/admin/ai/review"), tasks.ReviewPage)
	pages.POST("/ai/review/approval", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/review/approval"), tasks.DecideApproval)
	pages.POST("/ai/review/verdict", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/ai/review/verdict"), tasks.Verdict)
}

// setupTrafficResearchRoutes 挂载关键词研究的只读拉取入口。
func setupTrafficResearchRoutes(pages *web.Router, svc *seoservice.Service) {
	research := NewResearchHandle(svc)
	pages.GET("/traffic/keywords", mw.PageAuthz("/admin/traffic/keywords"), research.Page)
	pages.POST("/traffic/keywords/run", view.HTMLFragment,
		builtin.CasbinMiddlewareForPath("/admin/traffic/keywords/run"), research.Run)
}
