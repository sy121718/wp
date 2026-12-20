package middleware

import (
	"net/http"
	"strings"
	"sync"
)

// AuthzTarget 描述某路由实际执行的 (对象, 方法) 授权判据。
// 它只保存路由别名映射，不保存任何权限码或用户级授权结果。
type AuthzTarget struct {
	Obj string
	Act string
}

var (
	routeAuthzMu  sync.RWMutex
	routeAuthzMap = make(map[string]AuthzTarget)
)

func routeAuthzKey(method, pattern string) string {
	return strings.ToUpper(strings.TrimSpace(method)) + " " + strings.TrimSpace(pattern)
}

// RegisterRouteAuthz 在路由挂载期登记某路由实际委托的授权对象与方法，
// 供页面渲染期的 CanAccess 与真实鉴权中间件共享同一份定义（不跨请求缓存用户结论）。
func RegisterRouteAuthz(routeMethod, routePattern, targetObj, targetAct string) {
	if strings.TrimSpace(routePattern) == "" || strings.TrimSpace(targetObj) == "" {
		return
	}
	act := strings.ToUpper(strings.TrimSpace(targetAct))
	if act == "" {
		act = strings.ToUpper(strings.TrimSpace(routeMethod))
	}
	if act == "" {
		act = http.MethodGet
	}
	routeAuthzMu.Lock()
	routeAuthzMap[routeAuthzKey(routeMethod, routePattern)] = AuthzTarget{
		Obj: strings.TrimSpace(targetObj),
		Act: act,
	}
	routeAuthzMu.Unlock()
}

// ResolveRouteAuthz 查询已登记的路由授权别名；未登记返回 ok=false（调用方沿用原路径模式）。
func ResolveRouteAuthz(routeMethod, routePattern string) (obj, act string, ok bool) {
	routeAuthzMu.RLock()
	target, found := routeAuthzMap[routeAuthzKey(routeMethod, routePattern)]
	routeAuthzMu.RUnlock()
	if !found {
		return "", "", false
	}
	return target.Obj, target.Act, true
}

// ClearRouteAuthz 仅供测试隔离使用：清空已登记的路由授权别名。
func ClearRouteAuthz() {
	routeAuthzMu.Lock()
	routeAuthzMap = make(map[string]AuthzTarget)
	routeAuthzMu.Unlock()
}
