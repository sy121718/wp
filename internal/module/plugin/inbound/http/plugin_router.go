package pluginhttp

import (
	"context"
	admincontract "go_wp/internal/module/admin/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	pluginmodel "go_wp/internal/module/plugin/model"
	pluginservice "go_wp/internal/module/plugin/service"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"

	"gorm.io/gorm"
)

// SetupPluginRoutes 装配插件路由；返回的巡检任务由装配层统一启动与停止。
func SetupPluginRoutes(rg *mw.RouteGroup, db *gorm.DB, adminAuthz admincontract.AuthzContextService) (plugincontract.PluginService, []lifecycle.BackgroundTask) {
	m := pluginmodel.NewModel(db)
	svc := pluginservice.NewService(m)
	svc.SetAdminAuthz(adminAuthz)

	handle := NewHandle(svc)

	g := rg.Group("/plugin")
	g.POST("/install", handle.Install)
	g.GET("/list", handle.List)
	g.POST("/toggle", pageview.HTMLFragment, handle.Toggle)
	g.POST("/uninstall", pageview.HTMLFragment, handle.Uninstall)
	g.GET("/detail", handle.Detail)
	return svc, []lifecycle.BackgroundTask{
		{Name: "plugin.patrol", Start: func(ctx context.Context) func() {
			return pluginservice.StartPluginPatrolScheduler(ctx, svc)
		}},
	}
}
