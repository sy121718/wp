package analyticshttp

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsmcp "go_wp/internal/module/analytics/inbound/mcp"
	analyticstasks "go_wp/internal/module/analytics/inbound/tasks"
	analyticsservice "go_wp/internal/module/analytics/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
)

const (
	analyticsCollectRateLimit  = 60
	analyticsCollectRateWindow = time.Minute
)

// AnalyticsDeps 是 analytics 模块构造与挂载所需的依赖。
type AnalyticsDeps struct {
	Core   *appcore.Core
	Pepper string
}

// AnalyticsModule 是 analytics 模块的装配结果。
type AnalyticsModule struct {
	Service *analyticsservice.Service

	core  *appcore.Core
	tasks []lifecycle.BackgroundTask
}

// NewAnalyticsModule 构造 analytics 服务。
func NewAnalyticsModule(d AnalyticsDeps) *AnalyticsModule {
	svc := analyticsservice.NewService(d.Core.DB, d.Core.Projects, d.Pepper)
	return &AnalyticsModule{
		Service: svc,
		core:    d.Core,
		tasks:   analyticstasks.Tasks(svc),
	}
}

// Setup 是 analytics 模块唯一入口：采集、汇总与后台页面都在这里一次挂完。
func (m *AnalyticsModule) Setup() {
	if m == nil || m.Service == nil || m.core == nil || m.core.Platform == nil {
		return
	}
	p := m.core.Platform
	setupAnalyticsRoutes(p.Router, p.API, p.AdminPages, m.Service, m.core.Projects)
	if p.Tools != nil {
		if err := m.RegisterTools(p.Tools); err != nil {
			panic("analytics 工具注册失败: " + err.Error())
		}
	}
}

// setupAnalyticsRoutes 只建 Handle 并注册路由：服务由模块入口构造后传入。
// 打点盐、后台循环、MCP 工具都由启动层负责，这里不读配置。
func setupAnalyticsRoutes(engine *gin.Engine, api *mw.RouteGroup, adminPages *gin.RouterGroup,
	svc analyticscontract.AnalyticsService, projects projectcontract.ProjectLister) {
	handle := NewHandle(svc)

	if engine != nil {
		engine.POST("/analytics/collect",
			builtin.RequestRateLimitMiddleware(analyticsCollectRateLimit, analyticsCollectRateWindow),
			handle.Collect)
	}

	if api != nil {
		g := api.Group("/analytics")
		g.GET("/summary", handle.Summary)
	}

	setupAnalyticsPages(adminPages, svc, projects)
}

// setupAnalyticsPages 挂载 SEO 控制台页面；访问统计已并入 /admin/traffic。
func setupAnalyticsPages(pages *gin.RouterGroup, analytics analyticscontract.AnalyticsService,
	projects projectcontract.ProjectLister) {
	if pages == nil {
		return
	}
	seoPages := NewSEOPageHandle(analytics, projects)
	pages.GET("/seo",
		mw.PageAuthzAs("/api/seo/audit", http.MethodPost),
		seoPages.SEOPage)
}

// RegisterTools 把 analytics 的 MCP 工具注册到应用工具表。
func (m *AnalyticsModule) RegisterTools(reg *mcp.Registry) error {
	return analyticsmcp.RegisterTrafficTools(reg, m.Service)
}

// Tasks 交出 analytics 的后台循环。
func (m *AnalyticsModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
