package middleware

import (
	"go_wp/pkg/web"
)

// RouteGroup 是挂了鉴权链的路由组。
//
// 整组在创建时已经挂好中间件（CSRF、Casbin 等），组内注册路由不再携带权限码：
// 请求进来后由 CasbinMiddleware 用真实 URL 和 Method 查策略，放行或拒绝。
type RouteGroup struct {
	*web.Router
}

func NewRouteGroup(rg *web.Router) *RouteGroup {
	if rg == nil {
		panic("mw.NewRouteGroup 收到 nil 路由组（装配缺陷）")
	}
	return &RouteGroup{Router: rg}
}

func (g *RouteGroup) Group(relativePath string, middleware ...web.Middleware) *RouteGroup {
	return &RouteGroup{Router: g.Router.Group(relativePath, middleware...)}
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
