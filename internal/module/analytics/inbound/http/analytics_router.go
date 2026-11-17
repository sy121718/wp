package analyticshttp

import (
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	analyticscontract "go_wp/internal/module/analytics/contract"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
)

const (
	analyticsCollectRateLimit  = 60
	analyticsCollectRateWindow = time.Minute
)

// SetupAnalyticsRoutes 只建 Handle 并注册路由：服务由启动层构造后传入。
//
// 打点盐、后台循环、MCP 工具都由启动层负责（见 .superpowers/explicit-construction-domain.md），
// 这里不读配置、不登记任务、不注册工具。
func SetupAnalyticsRoutes(engine *gin.Engine, api *mw.RouteGroup, adminPages *gin.RouterGroup,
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

	SetupAnalyticsPages(adminPages, svc, projects)
}
