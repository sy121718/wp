package middleware

import (
	"github.com/gin-gonic/gin"
)

// Registry 是装配索引的占位类型。
//
// 鉴权只由 CasbinMiddleware 按请求的 URL + Method 查内存策略完成，
// 数据来自 sys_casbin_rule。路由注册不再登记任何权限事实，代码里也不再有权限码。
//
// 保留这个类型只为让模块装配函数签名（reg *Registry）在迁移期可编译。
type Registry struct{}

func NewRegistry() *Registry { return &Registry{} }

var defaultRegistry = &Registry{}

// RouteGroup 是挂了鉴权链的路由组。
//
// 整组在创建时已经挂好中间件（CSRF、Casbin 等），组内注册路由不再携带权限码：
// 请求进来后由 CasbinMiddleware 用真实 URL 和 Method 查策略，放行或拒绝。
type RouteGroup struct {
	*gin.RouterGroup
	reg *Registry
}

func NewRouteGroup(rg *gin.RouterGroup) *RouteGroup {
	return NewRouteGroupIn(defaultRegistry, rg)
}

func NewRouteGroupIn(reg *Registry, rg *gin.RouterGroup) *RouteGroup {
	if rg == nil {
		panic("mw.NewRouteGroupIn 收到 nil 路由组（装配缺陷）")
	}
	if reg == nil {
		reg = defaultRegistry
	}
	return &RouteGroup{RouterGroup: rg, reg: reg}
}

func (g *RouteGroup) Registry() *Registry { return g.reg }

func (g *RouteGroup) Group(relativePath string, handlers ...gin.HandlerFunc) *RouteGroup {
	return &RouteGroup{RouterGroup: g.RouterGroup.Group(relativePath, handlers...), reg: g.reg}
}

func (g *RouteGroup) Use(middleware ...gin.HandlerFunc) *RouteGroup {
	g.RouterGroup.Use(middleware...)
	return g
}

func (g *RouteGroup) GET(relativePath string, handlers ...gin.HandlerFunc) gin.IRoutes {
	return g.RouterGroup.GET(relativePath, handlers...)
}

func (g *RouteGroup) POST(relativePath string, handlers ...gin.HandlerFunc) gin.IRoutes {
	return g.RouterGroup.POST(relativePath, handlers...)
}

