package analyticshttp

import (
	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsmcp "go_wp/internal/module/analytics/inbound/mcp"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/auth"
	"go_wp/pkg/wiring"
)

// Assemble 是访问统计模块的装配入口：构造本模块、挂访客打点与后台页、交出能力。
//
// 匿名哈希的盐在模块内解析（analytics.pepper，缺失回退会话密钥并 Warn），
// 装配层只提供会话密钥这一事实，不再替模块决定盐的来路。
func Assemble(caps *wiring.Caps) {
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	svc, tasks := SetupAnalyticsRoutes(wiring.AuthorizedAPI(caps), wiring.Router(caps), wiring.DB(caps),
		auth.SessionSecret(), wiring.AdminPages(caps), projects)
	caps.Provide(analyticscontract.CapAnalyticsService, svc)
	caps.AddTasks(tasks...)

	if trafficTools, err := analyticsmcp.TrafficTools(svc); err != nil {
		panic("访问统计工具装配失败：" + err.Error())
	} else if err := wiring.Tools(caps).RegisterAll(trafficTools...); err != nil {
		panic("访问统计工具注册失败：" + err.Error())
	}
}
