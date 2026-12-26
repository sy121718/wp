package middleware

import (
	"net/http"

	"go_wp/pkg/web"
)

// PageAuthz 是页面 GET 的鉴权中间件：失败交共享失败出口。
//
// 应用只传权限对象/方法，不需要为后台再写一个拒绝器副本。
func PageAuthz(obj string) web.RouteMiddleware {
	return PageAuthzAs(obj, http.MethodGet)
}

// PageAuthzAs 是页面鉴权的显式方法版本（页面可复用别的操作的权限）。
func PageAuthzAs(obj, act string) web.RouteMiddleware {
	return guarded(casbinMiddleware(obj, act, "authz"), obj, act)
}
