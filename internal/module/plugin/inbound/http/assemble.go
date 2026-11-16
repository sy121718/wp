package pluginhttp

import (
	admincontract "go_wp/internal/module/admin/contract"
	plugincontract "go_wp/internal/module/plugin/contract"
	"go_wp/pkg/wiring"
)

// Assemble 是插件模块的装配入口：构造本模块、挂自己的后台页、把能力交出去。
//
// 插件只需要后台授权服务（判断「谁可以装插件」）；它不依赖其他业务模块，
// 因此这里的构造型依赖直接取用，注入型依赖才延迟绑定。
func Assemble(caps *wiring.Caps) {
	adminAuthz := wiring.Must[admincontract.AuthzContextService](caps, admincontract.CapAuthzContextService)

	svc, tasks := SetupPluginRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps), adminAuthz)
	caps.Provide(plugincontract.CapPluginService, svc)
	caps.AddTasks(tasks...)

	SetupPluginPages(wiring.RouteRegistry(caps), wiring.AdminPages(caps), svc)
}
