package blueprinthttp

import (
	blueprintservice "go_wp/internal/module/blueprint/service"
	mw "go_wp/pkg/middleware"
)

// SetupBlueprintRoutes 只挂端点：蓝图服务由应用启动层构造后传入。
func SetupBlueprintRoutes(g *mw.RouteGroup, svc *blueprintservice.Service) {
	if g == nil || svc == nil {
		return
	}
	handle := NewHandle(svc)
	group := g.Group("/blueprint")
	group.POST("/create", handle.Create)
	group.POST("/update", handle.Update)
	group.POST("/publish", handle.Publish)
	group.GET("/get", handle.Get)
	group.GET("/list", handle.List)
	group.POST("/delete", handle.Delete)
	group.GET("/init", handle.Init)
}
