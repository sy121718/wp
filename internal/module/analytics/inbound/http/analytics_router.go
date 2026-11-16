package analyticshttp

import (
	"context"
	"time"

	"go_wp/config"
	"go_wp/internal/middleware/builtin"
	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsmcp "go_wp/internal/module/analytics/inbound/mcp"
	analyticsmodel "go_wp/internal/module/analytics/model"
	analyticsservice "go_wp/internal/module/analytics/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/auth"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/wiring"
)

const (
	analyticsCollectRateLimit  = 60
	analyticsCollectRateWindow = time.Minute
)

func init() {
	wiring.Register[analyticscontract.AnalyticsService](analyticscontract.CapAnalyticsService, SetupAnalyticsRoutes)
}

// SetupAnalyticsRoutes 是访问统计模块唯一入口：取依赖、构造服务、挂访客打点与后台页、交出能力。
//
// 匿名哈希的盐在模块内解析（analytics.pepper，缺失回退会话密钥并 Warn），
// 装配期只提供会话密钥这一事实，不替模块决定盐的来路。
func SetupAnalyticsRoutes(caps *wiring.Caps) analyticscontract.AnalyticsService {
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	svc := analyticsservice.NewService(analyticsmodel.NewModel(wiring.DB(caps)), resolveAnonSalt(auth.SessionSecret()))

	svc.SetProjects(projects)
	handle := NewHandle(svc)

	router := wiring.Router(caps)
	if router != nil {
		router.POST("/analytics/collect",
			builtin.RequestRateLimitMiddleware(analyticsCollectRateLimit, analyticsCollectRateWindow),
			handle.Collect)
	}

	rg := wiring.AuthorizedAPI(caps)
	if rg != nil {
		g := rg.Group("/analytics")
		g.GET("/summary", handle.Summary)
	}

	setupAnalyticsPageRoutes(rg.Registry(), wiring.AdminPages(caps), svc, projects)

	caps.AddTasks(
		lifecycle.BackgroundTask{Name: "analytics.retention", Start: func(ctx context.Context) func() {
			return analyticsservice.StartAnalyticsRetentionScheduler(ctx, svc)
		}},
		lifecycle.BackgroundTask{Name: "analytics.rollup", Start: func(ctx context.Context) func() {
			return analyticsservice.StartAnalyticsRollupScheduler(ctx, svc)
		}},
	)

	if trafficTools, err := analyticsmcp.TrafficTools(svc); err != nil {
		panic("访问统计工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(trafficTools...); err != nil {
		panic("访问统计工具注册失败：" + err.Error())
	}

	caps.Provide(analyticscontract.CapAnalyticsService, svc)
	return svc
}

func resolveAnonSalt(sessionSecret string) string {
	configured := ""
	if v, err := config.GetViper(); err == nil && v != nil {
		configured = v.GetString("analytics.pepper")
	}
	salt, independent := analyticsservice.ResolveAnonSalt(configured, sessionSecret)
	if independent {
		if analyticsservice.WeakAnonSalt(salt) {
			logger.Scene("analytics").Warn("analytics.pepper 过短（建议用 openssl rand -hex 32 生成 64 位十六进制）：短盐可被枚举反查，带盐哈希会退化成裸哈希")
		}
		return salt
	}
	if salt == "" {
		logger.Scene("analytics").Warn("打点匿名哈希的盐为空（未配置 analytics.pepper 且会话密钥为空）：裸哈希可被枚举反查，请配置独立盐（openssl rand -hex 32）")
		return salt
	}
	logger.Scene("analytics").Warn("未配置 analytics.pepper：打点盐由会话密钥经 HKDF 派生，不泄露会话密钥，但轮换会话密钥会使历史 IP 哈希断档；建议配置独立盐（openssl rand -hex 32）")
	return salt
}
