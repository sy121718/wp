package pluginhttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	pluginservice "go_wp/internal/module/plugin/service"
	"go_wp/pkg/lifecycle"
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

// PluginConfig 是 plugin 模块构造自身所需的依赖。
type PluginConfig struct {
	DB    *gorm.DB
	Admin admincontract.AuthzContextService
}

// PluginModule 是 plugin 模块的装配结果。
type PluginModule struct {
	Service *pluginservice.Service

	tasks []lifecycle.BackgroundTask
}

// NewPluginModule 构造 plugin 服务。
func NewPluginModule(c PluginConfig) *PluginModule {
	svc := pluginservice.NewService(c.DB, c.Admin)
	return &PluginModule{
		Service: svc,
		tasks:   pluginservice.BackgroundTasks(svc),
	}
}

// Setup 挂载 plugin 的 API 与后台页面。
func (m *PluginModule) Setup(api *mw.RouteGroup, adminPages *gin.RouterGroup) {
	SetupPluginRoutes(api, adminPages, m.Service)
}

// Tasks 交出 plugin 的后台循环。
func (m *PluginModule) Tasks() []lifecycle.BackgroundTask {
	return m.tasks
}
