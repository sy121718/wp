package blueprinthttp

import (
	"gorm.io/gorm"

	blueprintservice "go_wp/internal/module/blueprint/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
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

// BlueprintConfig 是 blueprint 模块构造自身所需的依赖。
type BlueprintConfig struct {
	DB *gorm.DB
}

// BlueprintModule 是 blueprint 模块的装配结果。
type BlueprintModule struct {
	Service *blueprintservice.Service
}

// NewBlueprintModule 构造 blueprint 服务。
func NewBlueprintModule(c BlueprintConfig) *BlueprintModule {
	return &BlueprintModule{Service: blueprintservice.NewService(c.DB)}
}

// Setup 挂载 blueprint 的 HTTP 入口。
func (m *BlueprintModule) Setup(p *platform.Platform) {
	SetupBlueprintRoutes(p.API, m.Service)
}
