package blueprinthttp

import (
	"gorm.io/gorm"

	blueprintservice "go_wp/internal/module/blueprint/service"
	"go_wp/pkg/platform"
)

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

// Setup 是 blueprint 模块唯一入口。
func (m *BlueprintModule) Setup(p *platform.Platform) {
	if p == nil || m == nil || m.Service == nil || p.API == nil {
		return
	}
	handle := NewHandle(m.Service)
	group := p.API.Group("/blueprint")
	group.POST("/create", handle.Create)
	group.POST("/update", handle.Update)
	group.POST("/publish", handle.Publish)
	group.GET("/get", handle.Get)
	group.GET("/list", handle.List)
	group.POST("/delete", handle.Delete)
	group.GET("/init", handle.Init)
}
