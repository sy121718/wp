package blueprinthttp

import (
	blueprintservice "go_wp/internal/module/blueprint/service"
	"go_wp/pkg/platform"
)

// BlueprintDeps 是 blueprint 模块构造与挂载所需的依赖。
type BlueprintDeps struct {
	Platform *platform.Platform
}

// BlueprintModule 是 blueprint 模块的装配结果。
type BlueprintModule struct {
	Service *blueprintservice.Service

	platform *platform.Platform
}

// NewBlueprintModule 构造 blueprint 服务。
func NewBlueprintModule(d BlueprintDeps) *BlueprintModule {
	return &BlueprintModule{Service: blueprintservice.NewService(d.Platform.DB), platform: d.Platform}
}

// Setup 是 blueprint 模块唯一入口。
func (m *BlueprintModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil || m.platform.API == nil {
		return
	}
	handle := NewHandle(m.Service)
	group := m.platform.API.Group("/blueprint").Scene("blueprint").JSON()
	group.POST("/create", handle.Create)
	group.POST("/update", handle.Update)
	group.POST("/publish", handle.Publish)
	group.GET("/get", handle.Get)
	group.GET("/list", handle.List)
	group.POST("/delete", handle.Delete)
	group.GET("/init", handle.Init)
	group.GET("/visible", handle.ListVisible)
	group.POST("/save-from-page", handle.SaveFromPage)
	group.GET("/init-for-project", handle.InitForProject)
}
