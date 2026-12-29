package analyticshttp

import (
	"net/http"
	"time"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsservice "go_wp/internal/module/analytics/service"
	analyticstasks "go_wp/internal/module/analytics/tasks"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

const (
	analyticsCollectRateLimit  = 60
	analyticsCollectRateWindow = time.Minute
)

// AnalyticsDeps 是 analytics 模块构造与挂载所需的依赖。
type AnalyticsDeps struct {
	Platform         *platform.Platform
	Projects         projectcontract.ProjectReader
	Sites            projectcontract.SiteReader
	Pepper           string `wire:"secret"`
	PublicMiddleware []web.Middleware
}

// AnalyticsModule 是 analytics 模块的装配结果。
type AnalyticsModule struct {
	Service *analyticsservice.Service

	platform         *platform.Platform
	projects         projectcontract.ProjectReader
	publicMiddleware []web.Middleware
	tasks            []lifecycle.BackgroundTask
}

// NewAnalyticsModule 构造 analytics 服务。
func NewAnalyticsModule(d AnalyticsDeps) *AnalyticsModule {
	svc := analyticsservice.NewService(d.Platform.DB, d.Projects, d.Pepper)
	svc.LinkSites(d.Sites)
	return &AnalyticsModule{
		Service:          svc,
		platform:         d.Platform,
		projects:         d.Projects,
		publicMiddleware: d.PublicMiddleware,
		tasks:            analyticstasks.Tasks(svc),
	}
}

// Setup 是 analytics 模块唯一入口：采集、汇总与后台页面都在这里一次挂完。
func (m *AnalyticsModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	h := NewHandle(m.Service, m.projects)
	setupAnalyticsRoutes(p.Router, p.API, p.AdminPages, h, m.publicMiddleware)
	setupAnalyticsOpenAPI(p.OpenAPI, h)
}

func setupAnalyticsOpenAPI(api *web.Router, h *Handle) {
	if api == nil || h == nil || h.LoadSummary == nil {
		return
	}

	api.GET("/analytics/summary", h.OpenAPISummary).OpenAPI(web.APIMeta{Domain: "analytics", ActingAs: []web.APITarget{{Path: "/api/analytics/summary", Method: "GET"}}, Summary: "查询工程访问统计汇总（PV/UV 与排行）", Query: analyticsdto.SummaryReq{}})
}

// setupAnalyticsRoutes 注册路由：服务由模块入口构造后传入。
// 打点盐、后台循环、MCP 工具都由启动层负责，这里不读配置。
func setupAnalyticsRoutes(engine, api, adminPages *web.Router, handle *Handle, publicMW []web.Middleware) {
	if engine != nil {
		collect := engine.Group("", web.NoStore)
		collect.Use(publicMW...)
		collect.POST("/analytics/collect", mw.RequestRateLimitMiddleware(analyticsCollectRateLimit, analyticsCollectRateWindow), handle.Collect)
	}

	if api != nil {
		g := api.Group("/analytics").Scene(analyticsErrScene).JSON()
		g.GET("/summary", handle.Summary)
	}

	setupAnalyticsPages(adminPages, handle)
}

// setupAnalyticsPages 挂载 SEO 控制台页面；访问统计已并入 /admin/traffic。
func setupAnalyticsPages(pages *web.Router, seoPages *Handle) {
	if pages == nil {
		return
	}

	pages = pages.Scene(analyticsErrScene)
	pages.GET("/seo",
		mw.PageAuthzAs("/api/seo/audit", http.MethodPost),
		seoPages.SEOPage).Name("admin.analytics.seo")
}

// Tasks 交出 analytics 的后台循环。
func (m *AnalyticsModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
