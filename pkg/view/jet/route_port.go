package jet

import (
	"fmt"
	"sync"

	"go_wp/pkg/logger"
)

// RouteResolver 是只读路由反查：路由名 → URL。装配期由应用注入 web.Router.URL，
// 包内只持有函数值，不认识路由表实现，也不产生新的全局可变路由状态。
type RouteResolver func(name string, kv ...string) (string, error)

type routePort struct {
	resolve RouteResolver
	strict  bool
}

var (
	routeMu        sync.RWMutex
	routePortValue routePort
)

// SetRoutePort 在装配期登记路由反查实现，只应在启动期调用一次。
//
// strict 为真（开发期）时，未知路由名让模板渲染失败，拼错的名字当场暴露；
// 生产期记告警并把链接降级为 "#"，页面其余部分照常渲染。
func SetRoutePort(resolve RouteResolver, strict bool) {
	routeMu.Lock()
	defer routeMu.Unlock()
	routePortValue = routePort{resolve: resolve, strict: strict}
}

// RoutePort 读当前登记的路由反查实现与严格模式开关。
//
// 只服务启动期以外的隔离场景（测试夹具装配组合根后要恢复原端口），
// 业务代码不读它；返回的函数值只读，调用方不得借此改路由表。
func RoutePort() (RouteResolver, bool) {
	p := currentRoutePort()
	return p.resolve, p.strict
}

func currentRoutePort() routePort {
	routeMu.RLock()
	defer routeMu.RUnlock()
	return routePortValue
}

// route 是模板全局函数 route(name, kv...)：按路由名生成站内链接。
//
// 输出一定经过 safeURL：即使某个参数被塞进 "//evil.example.com" 也只会得到 "#"。
// 未装配路由端口时同样返回 "#"，与取词端口「缺失即空、不编造」同一口径。
func route(name string, kv ...any) (string, error) {
	p := currentRoutePort()
	if p.resolve == nil {
		return "#", nil
	}
	args, err := routeArgs(name, kv)
	if err != nil {
		return routeFailure(p, name, err)
	}
	href, err := p.resolve(name, args...)
	if err != nil {
		return routeFailure(p, name, err)
	}
	return safeURL(href), nil
}

// routeArgs 把模板侧的 variadic 参数整理成反查需要的成对字符串。
func routeArgs(name string, kv []any) ([]string, error) {
	if len(kv)%2 != 0 {
		return nil, fmt.Errorf("route(%q) 的参数必须成对出现（名字, 值），实际 %d 个", name, len(kv))
	}
	out := make([]string, 0, len(kv))
	for i, v := range kv {
		text := routeArgValue(v)
		if i%2 == 0 && text == "" {
			return nil, fmt.Errorf("route(%q) 的参数名不能为空", name)
		}
		out = append(out, text)
	}
	return out, nil
}

func routeArgValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case fmt.Stringer:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

func routeFailure(p routePort, name string, err error) (string, error) {
	if p.strict {
		return "", fmt.Errorf("模板 route(%q) 生成链接失败: %w", name, err)
	}
	logger.Scene("jet").With("route", name).Warn("模板引用了无法反查的路由名，链接降级为 #")
	return "#", nil
}
