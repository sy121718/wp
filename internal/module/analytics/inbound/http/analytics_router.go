package analyticshttp

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsmcp "go_wp/internal/module/analytics/inbound/mcp"
	analyticstasks "go_wp/internal/module/analytics/inbound/tasks"
	analyticsservice "go_wp/internal/module/analytics/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

const (
	analyticsCollectRateLimit  = 60
	analyticsCollectRateWindow = time.Minute
)

// AnalyticsConfig 是 analytics 模块构造自身所需的依赖。
type AnalyticsConfig struct {
	DB       *gorm.DB
	Projects projectcontract.ProjectService
	Pepper   string
}

// AnalyticsModule 是 analytics 模块的装配结果。
type AnalyticsModule struct {
	Service *analyticsservice.Service

	tasks []lifecycle.BackgroundTask
}

// NewAnalyticsModule 构造 analytics 服务。
func NewAnalyticsModule(c AnalyticsConfig) *AnalyticsModule {
	svc := analyticsservice.NewService(c.DB, c.Projects, c.Pepper)
	return &AnalyticsModule{
		Service: svc,
		tasks:   analyticstasks.Tasks(svc),
	}
}

// Setup 是 analytics 模块唯一入口：采集、汇总与后台页面都在这里一次挂完。
func (m *AnalyticsModule) Setup(p *platform.Platform, projects projectcontract.ProjectService) {
	if p == nil || m == nil || m.Service == nil {
		return
	}
	setupAnalyticsRoutes(p.Router, p.API, p.AdminPages, m.Service, projects)
	if p.Tools != nil {
		if err := m.RegisterTools(p.Tools); err != nil {
			panic("analytics 工具注册失败: " + err.Error())
		}
	}
}

// setupAnalyticsRoutes 只建 Handle 并注册路由：服务由模块入口构造后传入。
// 打点盐、后台循环、MCP 工具都由启动层负责，这里不读配置。
func setupAnalyticsRoutes(engine *gin.Engine, api *mw.RouteGroup, adminPages *gin.RouterGroup,
	svc analyticscontract.AnalyticsService, projects projectcontract.ProjectService) {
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

// setupAnalyticsPages 挂载访问统计与 SEO 控制台页面；它只由 setupAnalyticsRoutes 调用。
func setupAnalyticsPages(pages *gin.RouterGroup, analytics analyticscontract.AnalyticsService,
	projects projectcontract.ProjectService) {
	if pages == nil {
		return
	}
	analyticsPages := NewAnalyticsPageHandle(analytics, projects)
	pages.GET("/analytics",
		mw.PageAuthz("/api/analytics/summary"),
		analyticsPages.AnalyticsPage)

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
