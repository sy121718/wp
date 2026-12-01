package blueprinthttp

import (
	"go_wp/internal/appcore"
	blueprintservice "go_wp/internal/module/blueprint/service"
)

// BlueprintDeps 是 blueprint 模块构造与挂载所需的依赖。
type BlueprintDeps struct {
	Core *appcore.Core
}

// BlueprintModule 是 blueprint 模块的装配结果。
type BlueprintModule struct {
	Service *blueprintservice.Service

	core *appcore.Core
}

// NewBlueprintModule 构造 blueprint 服务。
func NewBlueprintModule(d BlueprintDeps) *BlueprintModule {
	return &BlueprintModule{Service: blueprintservice.NewService(d.Core.DB), core: d.Core}
}

// Setup 是 blueprint 模块唯一入口。
func (m *BlueprintModule) Setup() {
	if m == nil || m.Service == nil || m.core == nil || m.core.Platform == nil || m.core.API == nil {
		return
	}
	handle := NewHandle(m.Service)
	group := m.core.API.Group("/blueprint")
	group.POST("/create", handle.Create)
	group.POST("/update", handle.Update)
	group.POST("/publish", handle.Publish)
	group.GET("/get", handle.Get)
	group.GET("/list", handle.List)
	group.POST("/delete", handle.Delete)
	group.GET("/init", handle.Init)
}
