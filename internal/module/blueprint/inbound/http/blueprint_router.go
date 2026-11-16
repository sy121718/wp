package blueprinthttp

import (
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	blueprintmodel "go_wp/internal/module/blueprint/model"
	blueprintservice "go_wp/internal/module/blueprint/service"
	"go_wp/pkg/wiring"
)

// init 登记本模块的构造配方：容器第一次取用蓝图能力时才真正构造。
func init() {
	wiring.Register[blueprintcontract.BlueprintService](blueprintcontract.CapBlueprintService, SetupBlueprintRoutes)
}

// SetupBlueprintRoutes 是蓝图模块唯一入口：取依赖、构造服务、挂路由、交出能力。
func SetupBlueprintRoutes(caps *wiring.Caps) blueprintcontract.BlueprintService {
	svc := blueprintservice.NewService(blueprintmodel.NewModel(wiring.DB(caps)))
	handle := NewHandle(svc)

	g := wiring.AuthorizedAPI(caps).Group("/blueprint")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)
	g.POST("/publish", handle.Publish)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)
	g.POST("/delete", handle.Delete)
	g.GET("/init", handle.Init)
	caps.Provide(blueprintcontract.CapBlueprintService, svc)
	return svc
}
