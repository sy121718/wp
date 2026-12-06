package middleware

import (
	"go_wp/pkg/web"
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
	*web.Router
	reg *Registry
}

func NewRouteGroup(rg *web.Router) *RouteGroup {
	return NewRouteGroupIn(defaultRegistry, rg)
}

func NewRouteGroupIn(reg *Registry, rg *web.Router) *RouteGroup {
	if rg == nil {
		panic("mw.NewRouteGroupIn 收到 nil 路由组（装配缺陷）")
	}
	if reg == nil {
		reg = defaultRegistry
	}
	return &RouteGroup{Router: rg, reg: reg}
}

func (g *RouteGroup) Registry() *Registry { return g.reg }

func (g *RouteGroup) Group(relativePath string, middleware ...web.Middleware) *RouteGroup {
	return &RouteGroup{Router: g.Router.Group(relativePath, middleware...), reg: g.reg}
}

func (g *RouteGroup) Use(middleware ...web.Middleware) *RouteGroup {
	g.Router.Use(middleware...)
	return g
}

// GET / POST 转发到底座，参数形状与 web.Router 一致（中间件在前、处理器在最后）。
//
// 返回 *web.RouteHandle 以便链式 .Name(...) 声明反向路由名（T62-I）；
// 忽略返回值的存量注册点不受影响。
func (g *RouteGroup) GET(relativePath string, args ...any) *web.RouteHandle {
	return g.Router.GET(relativePath, args...)
}

func (g *RouteGroup) POST(relativePath string, args ...any) *web.RouteHandle {
	return g.Router.POST(relativePath, args...)
}
