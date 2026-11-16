package pluginhttp

import (
	"context"

	admincontract "go_wp/internal/module/admin/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	pluginmodel "go_wp/internal/module/plugin/model"
	pluginservice "go_wp/internal/module/plugin/service"
	"go_wp/pkg/lifecycle"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[plugincontract.PluginService](plugincontract.CapPluginService, SetupPluginRoutes)
}

// SetupPluginRoutes 是插件模块唯一入口：取依赖、构造服务、挂路由与后台页、交出能力。
//
// 插件只依赖后台授权服务（判断「谁可以装插件」），没有与其他业务模块的环。
func SetupPluginRoutes(caps *wiring.Caps) plugincontract.PluginService {
	adminAuthz := wiring.Must[admincontract.AuthzContextService](caps, admincontract.CapAuthzContextService)

	svc := pluginservice.NewService(pluginmodel.NewModel(wiring.DB(caps)))
	svc.SetAdminAuthz(adminAuthz)

	handle := NewHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/plugin")
	g.POST("/install", handle.Install)
	g.GET("/list", handle.List)
	g.POST("/toggle", pageview.HTMLFragment, handle.Toggle)
	g.POST("/uninstall", pageview.HTMLFragment, handle.Uninstall)
	g.GET("/detail", handle.Detail)

	caps.AddTasks(lifecycle.BackgroundTask{Name: "plugin.patrol", Start: func(ctx context.Context) func() {
		return pluginservice.StartPluginPatrolScheduler(ctx, svc)
	}})

	SetupPluginPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc)

	caps.Provide(plugincontract.CapPluginService, svc)
	return svc
}
