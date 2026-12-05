// Package web 是控制面 HTTP 出口的极薄底座：路由、协议声明、上下文与结果。
//
// 设计约束（T56-S0）：
//   - 只用 Go 标准库 net/http，不引入第三方路由框架；
//   - 协议由**路由注册处声明**（HTMLPage / HTMLFragment / JSON / Stream），
//     失败输出按声明的协议决定，不按 /api 前缀、Accept 或 HX-Request 猜；
//   - 中间件是 `func(Handler) Handler` 的纯函数链，可嵌套分组继承；
//   - 结果（Result）是「怎么写出这一屏」的声明，写出时机由 Router 统一控制：
//     未写出前错误可改协议输出，写出后一律不再重写（见 response_writer.go）。
//
// 本包不含业务语义、不读数据库、不做取词；渲染通过 Renderer 端口注入，
// 由 pkg/view 在 S1 落地实现。
package web

import (
	"net/http"
	"path"
	"sort"
	"strings"
)

// Handler 是路由处理函数：返回 Result 由底座统一写出。
//
// 返回 Result 而不是直接写 ResponseWriter，是为了让「协议」与「写出」分开：
// 处理函数只声明结果，底座据路由声明的协议决定状态码与响应体形状。
type Handler func(c *Ctx) Result

// Middleware 包装 Handler：中间件自身也可以直接返回 Result（如鉴权失败）。
type Middleware func(Handler) Handler

// RouteInfo 是路由元信息：权限审计与诊断页读它，不参与鉴权判定。
type RouteInfo struct {
	Method   string
	Path     string
	Protocol Protocol
}

// route 是编译后的路由条目：段级模式，`{name}` 捕获单段。
type route struct {
	method   string
	pattern  string
	segments []string
	handler  Handler
	protocol Protocol
	// middleware 是注册时刻的中间件链副本：同一路由表被多个分组共享，
	// 链必须跟着路由走，不能在 ServeHTTP 里取当前 Router 的全局链。
	middleware []Middleware
}

// Router 是最小路由器：段级匹配 + 方法分发，404/405 都走协议感知输出。
//
// 不用 http.ServeMux 的方法模式，因为这里需要把「路径存在但方法不匹配」的 405
// 也按声明协议输出，而 ServeMux 的 405 由内部生成、无法定制响应形状。
type Router struct {
	routes     *[]*route
	middleware []Middleware
	prefix     string
	renderer   Renderer
}

// New 创建路由器；renderer 可为 nil（此时 HTML 协议的错误输出退化为最小片段）。
func New(renderer Renderer) *Router {
	table := make([]*route, 0, 32)
	return &Router{routes: &table, renderer: renderer}
}

// Use 追加全局中间件，必须在注册路由之前调用。
func (r *Router) Use(mw ...Middleware) {
	r.middleware = append(r.middleware, mw...)
}

// Group 返回带公共前缀与中间件的子路由。
//
// 子组继承父组中间件：`/admin` 上的鉴权对 `/admin/system/*` 自动生效，
// 不需要在每处重复声明。
func (r *Router) Group(prefix string, mw ...Middleware) *Router {
	chain := make([]Middleware, 0, len(r.middleware)+len(mw))
	chain = append(chain, r.middleware...)
	chain = append(chain, mw...)
	return &Router{
		routes:     r.routes, // 共享同一份路由表：子组注册的路由父组同样可见
		middleware: chain,
		prefix:     r.prefix + normalizePrefix(prefix),
		renderer:   r.renderer,
	}
}

func normalizePrefix(prefix string) string {
	if prefix == "" || prefix == "/" {
		return ""
	}
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	return strings.TrimSuffix(prefix, "/")
}

// GET / POST / PUT / PATCH / DELETE / HEAD 是一组常用注册快捷方法。
func (r *Router) GET(path string, h Handler)    { r.Handle(http.MethodGet, path, h) }
func (r *Router) POST(path string, h Handler)   { r.Handle(http.MethodPost, path, h) }
func (r *Router) PUT(path string, h Handler)    { r.Handle(http.MethodPut, path, h) }
func (r *Router) PATCH(path string, h Handler)  { r.Handle(http.MethodPatch, path, h) }
func (r *Router) DELETE(path string, h Handler) { r.Handle(http.MethodDelete, path, h) }
func (r *Router) HEAD(path string, h Handler)   { r.Handle(http.MethodHead, path, h) }

// Handle 注册一条路由；协议缺省为 ProtocolHTMLPage。
func (r *Router) Handle(method, path string, h Handler) {
	r.HandleWithProtocol(method, path, ProtocolHTMLPage, h)
}

// HandleWithProtocol 显式声明响应协议。
func (r *Router) HandleWithProtocol(method, path string, p Protocol, h Handler) {
	full := r.prefix + ensureLeadingSlash(path)
	chain := make([]Middleware, len(r.middleware))
	copy(chain, r.middleware)
	*r.routes = append(*r.routes, &route{
		method:     method,
		pattern:    full,
		segments:   splitSegments(full),
		handler:    h,
		protocol:   p,
		middleware: chain,
	})
}

func ensureLeadingSlash(path string) string {
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		return "/" + path
	}
	return path
}

// splitSegments 把模式拆成段：`/a/{id}/b` → ["a", "{id}", "b"]。
func splitSegments(pattern string) []string {
	if pattern == "/" {
		return nil
	}
	trimmed := strings.Trim(pattern, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

// matchSegments 段级匹配：静态段逐字比较，`{name}` 捕获单段非空值。
func matchSegments(pattern []string, actual []string, params map[string]string) bool {
	if len(pattern) != len(actual) {
		return false
	}
	for i, seg := range pattern {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			if actual[i] == "" {
				return false
			}
			if params != nil {
				params[strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}")] = actual[i]
			}
			continue
		}
		if seg != actual[i] {
			return false
		}
	}
	return true
}

// Routes 返回已注册路由（按注册顺序），供权限审计与诊断页使用。
func (r *Router) Routes() []RouteInfo {
	out := make([]RouteInfo, 0, len(*r.routes))
	for _, rt := range *r.routes {
		out = append(out, RouteInfo{Method: rt.method, Path: rt.pattern, Protocol: rt.protocol})
	}
	return out
}

// ServeHTTP 实现 http.Handler：匹配、方法分发、协议感知的 404/405。
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	path := cleanPath(req.URL.Path)
	segments := splitSegments(path)

	var (
		pathMatched bool
		allowed     []string
	)
	for _, rt := range *r.routes {
		params := map[string]string{}
		if !matchSegments(rt.segments, segments, params) {
			continue
		}
		pathMatched = true
		if rt.method != req.Method {
			allowed = append(allowed, rt.method)
			continue
		}
		r.dispatch(w, req, rt, params)
		return
	}

	if pathMatched {
		// 路径存在但方法不匹配：405 + Allow 头，响应体按 Accept/协议回落 JSON。
		sort.Strings(allowed)
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		writeFallback(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeFallback(w, http.StatusNotFound, "not found")
}

// dispatch 组装中间件链并写出结果。
func (r *Router) dispatch(w http.ResponseWriter, req *http.Request, rt *route, params map[string]string) {
	c := newCtx(w, req, rt.protocol, r.renderer)
	c.Params = params

	handler := rt.handler
	for i := len(rt.middleware) - 1; i >= 0; i-- {
		handler = rt.middleware[i](handler)
	}

	result := handler(c)
	if c.Written() {
		// 处理函数自己写了响应（流式下载、SSE、提前写出）：正文已发给客户端，
		// 此时再渲染 Result 只会把错误片段追加到合法正文后面。
		return
	}
	if result == nil {
		writeFallback(c.Writer(), http.StatusNoContent, "")
		return
	}
	if err := result.Render(c); err != nil && !c.Written() {
		writeFallback(c.Writer(), http.StatusInternalServerError, "internal error")
	}
}

// cleanPath 规范化请求路径：去掉重复斜杠与 `.`/`..`，保留尾斜杠语义。
//
// 尾斜杠必须保留：`/admin/` 与 `/admin` 在本仓是两条不同路由（列表页 vs 重定向），
// 统一折叠会让其中一条永远 404。
func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	trailing := strings.HasSuffix(p, "/") && p != "/"
	cleaned := path.Clean(p)
	if trailing && cleaned != "/" {
		cleaned += "/"
	}
	return cleaned
}
