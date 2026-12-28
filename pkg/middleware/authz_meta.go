package middleware

import (
	"net/http"
	"strings"

	"go_wp/pkg/web"
)

// RouteAuthzMetaKey 是挂在 *web.RouteHandle 元数据上的鉴权目标键。
// 路由器本身不解释权限语义，仅按实例存储与反查。
const RouteAuthzMetaKey = "authz.target"

// AuthzTarget 描述某条路由实际执行的 (对象, 方法) 授权判据。
type AuthzTarget struct {
	Obj string
	Act string
}

func normalizeTarget(routeMethod, obj, act string) AuthzTarget {
	obj = strings.TrimSpace(obj)
	act = strings.ToUpper(strings.TrimSpace(act))
	if act == "" {
		act = strings.ToUpper(strings.TrimSpace(routeMethod))
	}
	if act == "" {
		act = http.MethodGet
	}
	return AuthzTarget{Obj: obj, Act: act}
}

// GuardPage 为页面路由一次性声明并挂载 GET 鉴权中间件与渲染侧授权目标。
// 同一条路由重复声明且目标冲突时会立即 panic，杜绝静默覆盖或双登记漂移。
func GuardPage(h *web.RouteHandle, obj string) *web.RouteHandle {
	return GuardPageAs(h, obj, http.MethodGet)
}

// GuardPageAs 为页面路由一次性声明并挂载显式方法鉴权中间件与渲染侧授权目标。
func GuardPageAs(h *web.RouteHandle, obj, act string) *web.RouteHandle {
	if h == nil {
		panic("middleware: GuardPageAs 收到空路由句柄")
	}
	t := normalizeTarget(h.Method(), obj, act)
	return h.SetMeta(RouteAuthzMetaKey, t).Use(PageAuthzAs(t.Obj, t.Act).Run)
}

// GuardFragment 为片段/写接口路由一次性声明并挂载鉴权中间件与渲染侧授权目标。
// 方法默认取该路由实际注册的 HTTP 方法。
func GuardFragment(h *web.RouteHandle, obj string) *web.RouteHandle {
	if h == nil {
		panic("middleware: GuardFragment 收到空路由句柄")
	}
	return GuardFragmentAs(h, obj, h.Method())
}

// GuardFragmentAs 为片段/写接口路由一次性声明并挂载显式方法鉴权中间件与渲染侧授权目标。
func GuardFragmentAs(h *web.RouteHandle, obj, act string) *web.RouteHandle {
	if h == nil {
		panic("middleware: GuardFragmentAs 收到空路由句柄")
	}
	t := normalizeTarget(h.Method(), obj, act)
	return h.SetMeta(RouteAuthzMetaKey, t).Use(CasbinMiddlewareForPathAs(t.Obj, t.Act).Run)
}

// RouteAuthz 按入口本身的注册模式和请求方法授权，同时登记供导航和渲染使用的目标。
func RouteAuthz() web.RouteMiddleware {
	return guarded(CasbinMiddleware(), "", "")
}

// 多个独立守卫要求同时通过，不能把其中任意一个当成完整授权。
const AdditionalAuthzKey = "authz.additional"

func guarded(run web.Middleware, obj, act string) web.RouteMiddleware {
	return web.RouteMiddleware{Run: run, Bind: func(h *web.RouteHandle) {
		target := normalizeTarget(h.Method(), obj, act)
		if target.Obj == "" {
			target.Obj = h.Pattern()
		}
		if prior, ok := h.Meta(RouteAuthzMetaKey).(AuthzTarget); ok && prior != target {
			extra, _ := h.Meta(AdditionalAuthzKey).(*[]AuthzTarget)
			if extra == nil {
				extra = new([]AuthzTarget)
				h.SetMeta(AdditionalAuthzKey, extra)
			}
			*extra = append(*extra, target)
			return
		}
		h.SetMeta(RouteAuthzMetaKey, target)
	}}
}
