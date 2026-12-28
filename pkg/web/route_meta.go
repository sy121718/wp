package web

import (
	"fmt"
	"strings"
)

// Method 返回该路由注册的 HTTP 方法。
func (h *RouteHandle) Method() string {
	if h == nil || h.route == nil {
		return ""
	}
	return h.route.method
}

// Pattern 返回含分组前缀的完整注册模式，参数保留占位符。
func (h *RouteHandle) Pattern() string {
	if h == nil || h.route == nil {
		return ""
	}
	return h.route.pattern
}

// Use 在当前路由挂载期追加前置中间件（位于分组中间件之后、处理器之前）并重编译调用链。
// 仅供路由装配期调用，不用于请求期动态修改。
func (h *RouteHandle) Use(mws ...Middleware) *RouteHandle {
	if h == nil || h.route == nil {
		panic("web: 在空路由句柄上追加中间件")
	}
	if len(mws) == 0 {
		return h
	}
	chain := make([]Middleware, 0, len(h.route.middleware)+len(mws))
	chain = append(chain, h.route.middleware...)
	chain = append(chain, mws...)
	names := make([]string, 0, len(chain)+1)
	for _, m := range chain {
		names = append(names, funcName(m))
	}
	names = append(names, h.route.handlerName)
	h.route.middleware = chain
	h.route.mwNames = names
	h.route.compiledChain = compileMiddlewareChain(chain, h.route.handler)
	return h
}

// SetMeta 在当前路由上写入按 Router 实例隔离的元数据。
// 若同键已存在且值不同则 panic，防止冲突声明静默覆盖。
func (h *RouteHandle) SetMeta(key string, val any) *RouteHandle {
	if h == nil || h.route == nil {
		panic("web: 在空路由句柄上写入元数据")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		panic("web: 路由元数据键不能为空")
	}
	if h.route.meta == nil {
		h.route.meta = make(map[string]any, 1)
	}
	if prev, exists := h.route.meta[key]; exists && prev != val {
		panic(fmt.Sprintf("web: 路由 %s %s 元数据 %q 重复登记且值冲突", h.route.method, h.route.pattern, key))
	}
	h.route.meta[key] = val
	return h
}

// RouteMatch 提供路由模式和元数据的只读查询，不暴露装配期句柄或元数据表。
type RouteMatch struct {
	Pattern string
	meta    map[string]any
}

// Meta 返回注册时声明的值，未声明时返回 nil。调用方不得修改共享的值。
func (m RouteMatch) Meta(key string) any { return m.meta[key] }

// LookupRoute 按当前实例的静态表和前缀树查询一次，可读取多个键，不执行中间件或处理器。
func (r *Router) LookupRoute(method, rawPath string) (RouteMatch, bool) {
	if r == nil || r.index == nil {
		return RouteMatch{}, false
	}
	cleaned := rawPath
	if !isCleanPath(rawPath) {
		cleaned = cleanPath(rawPath)
	}
	var res matchResult
	r.index.lookup(strings.ToUpper(strings.TrimSpace(method)), cleaned, &res)
	rt := res.rt
	if rt == nil {
		rt = res.headRoute
	}
	if rt == nil {
		return RouteMatch{}, false
	}
	return RouteMatch{Pattern: rt.pattern, meta: rt.meta}, true
}

// MatchRouteMeta 查询命中路由的模式与指定元数据。matched 只表示命中路由。
func (r *Router) MatchRouteMeta(method, rawPath, key string) (pattern string, val any, matched bool) {
	m, ok := r.LookupRoute(method, rawPath)
	return m.Pattern, m.Meta(key), ok
}

// RouteMeta 按注册的 (method, pattern) 读取元数据，供运行时审计导出结构化授权声明使用。
func (r *Router) RouteMeta(method, pattern, key string) (any, bool) {
	if r == nil || r.routes == nil {
		return nil, false
	}
	m := strings.ToUpper(strings.TrimSpace(method))
	for _, rt := range *r.routes {
		if rt.method == m && rt.pattern == pattern {
			if rt.meta == nil {
				return nil, false
			}
			val, ok := rt.meta[key]
			return val, ok
		}
	}
	return nil, false
}

// RouteMiddleware 让内联中间件在注册时记录声明，同时保持原来的执行顺序。
type RouteMiddleware struct {
	Run  Middleware
	Bind func(*RouteHandle)
}

// WithMeta 将元数据限定在返回的路由组，子组继承，兄弟组互不影响。
func (r *Router) WithMeta(key string, value any) *Router {
	cp := r.clone()
	cp.defaults = make(map[string]any, len(r.defaults)+1)
	for k, v := range r.defaults {
		cp.defaults[k] = v
	}
	cp.defaults[key] = value
	return cp
}

func (h *RouteHandle) Meta(key string) any { return h.route.meta[key] }
