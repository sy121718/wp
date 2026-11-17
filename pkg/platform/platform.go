// Package platform 定义应用启动期创建的共享平台句柄。
//
// 这里只装基础设施对象（DB、路由组、注册表、任务/工具句柄），不装业务服务：
// 业务实例仍由各模块入口构造，组合根只负责把平台句柄和共享实例分发下去。
package platform

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
)

// Platform 是一次应用启动共享的平台句柄。
type Platform struct {
	DB     *gorm.DB
	Router *gin.Engine

	// API 是已挂鉴权链的 /api 组；BaseAPI 是未挂组内鉴权的 /api 基础组。
	API     *mw.RouteGroup
	BaseAPI *gin.RouterGroup

	Registry       *mw.Registry
	AdminPages     *gin.RouterGroup
	WorkbenchPages *gin.RouterGroup
	Backlog        *readyz.Registry
	Fanout         *publish.Fanout
	Tools          *mcp.Registry
	Idem           mcp.IdempotencyStore
}

// NewRouteGroup 在基础 API 上建一个模块自管鉴权的路由组。
func (p *Platform) NewRouteGroup() *mw.RouteGroup {
	if p == nil {
		return nil
	}
	return mw.NewRouteGroupIn(p.Registry, p.BaseAPI)
}
