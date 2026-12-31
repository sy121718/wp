package routers

import (
	adminhttp "go_wp/internal/module/admin/http"
	"go_wp/pkg/platform"
)

// 只在测试构建中交给外部测试包，避免在夹具中重写会话和 CSRF 中间件链。
func WireAdminSessionForTest(p *platform.Platform) {
	module := adminhttp.NewAdminModule(adminhttp.AdminDeps{Platform: p})
	a := assembly{router: p.Router, authorizedAPI: authorizedAPIGroup(p.BaseAPI)}
	p.API = a.authorizedAPI
	a.attachAdminGroups(&moduleWiring{platform: p, admin: module})
	adminhttp.SetupRoutes(p, module.Service, false)
}
