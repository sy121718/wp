// Package platform 定义应用启动期创建的共享平台句柄。
//
// 这里只装基础设施对象（DB、路由组、注册表、任务/工具句柄），不装业务服务：
// 业务实例仍由各模块入口构造，组合根只负责把平台句柄和共享实例分发下去。
package platform

import (
	"go_wp/pkg/feature"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
	"go_wp/pkg/web/readyz"
	"gorm.io/gorm"
)

// Platform 是一次应用启动共享的平台句柄。
type Platform struct {
	DB       *gorm.DB
	Router   *web.Router
	Features *feature.Manager

	// API 是已挂鉴权链的 /api 组；BaseAPI 是未挂组内鉴权的 /api 基础组。
	API     *web.Router
	BaseAPI *web.Router

	// OpenAPI 是已挂 OpenAPI 鉴权（Bearer 令牌）+ Casbin + 幂等中间件的 /api/v1 组；
	// OpenAPIRoot 是只挂 OpenAPI 鉴权的 /api/v1 根组（发现端点用）。
	OpenAPI     *web.Router
	OpenAPIRoot *web.Router

	AdminPages     *web.Router
	WorkbenchPages *web.Router
	Backlog        *readyz.Registry
	Fanout         *publish.Fanout
}

// NewRouteGroup 在基础 API 上建一个模块自管鉴权的路由组。
func (p *Platform) NewRouteGroup() *web.Router {
	if p == nil {
		return nil
	}
	return p.BaseAPI
}
