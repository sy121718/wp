package pluginhttp

import (
	"github.com/gin-gonic/gin"

	plugincontract "go_wp/internal/module/plugin/contract"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// SetupPluginRoutes 只建 Handle 并注册路由：服务由启动层构造后传入。
//
// 巡检循环由启动层统一登记（pluginservice.BackgroundTasks）。
func SetupPluginRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup, svc plugincontract.PluginService) {
	if api == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/plugin")
	g.POST("/install", handle.Install)
	g.GET("/list", handle.List)
	g.POST("/toggle", pageview.HTMLFragment, handle.Toggle)
	g.POST("/uninstall", pageview.HTMLFragment, handle.Uninstall)
	g.GET("/detail", handle.Detail)

	SetupPluginPages(adminPages, svc)
}
