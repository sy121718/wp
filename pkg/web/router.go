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
type Middleware func(c *Ctx)

// RouteInfo 是路由元信息：权限审计与诊断页读它，不参与鉴权判定。
type RouteInfo struct {
	Method   string
	Path     string
	Protocol Protocol

	// Handler 是这条路由处理器的 runtime 全名（审计与测试断言用）。
	// 必须给名字而不是函数值：注册期处理器已被包成适配闭包，
	// 事后取只能拿到 web.H.func1，静态对账工具就无法回映射到源码处理器。
	Handler string

	// Name 是链式 .Name(...) 声明的路由名；空表示未命名。
	Name string
}

// route 是编译后的路由条目：段级模式，`{name}` 捕获单段。
type route struct {
	method   string
	pattern  string
	segments []string
	handler  Handler
	protocol Protocol
	// handlerName 是注册时刻处理器函数的 runtime 名字。
	// handler 字段可能是包装闭包（web.H 适配器），闭包名不指向源码方法，
	// 静态对账工具（cmd/write-contracts）要靠这个名字回映射到真实处理器。
	handlerName string
	// name 是链式 .Name(...) 声明的全局唯一路由名，供 URL 反查。
	name string
	// declared 表示协议来自路由级显式声明（view.HTMLPage/HTMLFragment 或 .Page/.Fragment/.JSON/.Stream），
	// 而不是 GET 的缺省值。
	declared bool
	// scene 是路由组或路由声明的场景名，供底座 ErrorHandler 归类日志与失败出口。
	scene string
	// middleware 是注册时刻的中间件链副本：同一路由表被多个分组共享，
	// 链必须跟着路由走，不能在 ServeHTTP 里取当前 Router 的全局链。
	middleware []Middleware
}

// Router 是最小路由器：段级匹配 + 方法分发，404/405 都走协议感知输出。
//
// 不用 http.ServeMux 的方法模式，因为这里需要把「路径存在但方法不匹配」的 405
// 也按声明协议输出，而 ServeMux 的 405 由内部生成、无法定制响应形状。
// fallbacks 是 404/405 的自定义兜底处理函数。
//
// 放在共享指针里而不是 Router 字段上：分组注册的路由父组同样可见，
// 兜底也必须跟着路由表走，否则在子组上声明的兜底只对子组生效。
type fallbacks struct {
	noRoute  Handler
	noMethod Handler
}

// routerHooks 持有一次应用启动装配的共享底座钩子，与 routes/names 同源共享。
type routerHooks struct {
	renderer       Renderer
	errorHandler   ErrorHandler
	successHandler SuccessHandler
	viewPreparer   ViewPreparer
	jsonResponder  JSONResponder
}

type Router struct {
	routes          *[]*route
	middleware      []Middleware
	prefix          string
	renderer        Renderer
	scene           string
	defaultProto    Protocol
	hasDefaultProto bool
	trustProxies    bool
	fallback        *fallbacks
	hooks           *routerHooks
	// names 是命名路由索引，与 routes 一样共享：子组命名的路由父组同样能反查。
	names *routeNames
}

// New 创建路由器；renderer 可为 nil（此时 HTML 协议的错误输出退化为最小片段）。
func New(renderer Renderer) *Router {
	table := make([]*route, 0, 32)
	return &Router{
		routes:   &table,
		renderer: renderer,
		fallback: &fallbacks{},
		hooks:    &routerHooks{renderer: renderer},
		names:    &routeNames{index: make(map[string]*route, 32)},
	}
}

// Use 追加全局中间件，必须在注册路由之前调用。
func (r *Router) Use(mw ...Middleware) {
	r.middleware = append(r.middleware, mw...)
}

// Group 返回带公共前缀与中间件的子路由。
//
// 子组继承父组中间件、Scene 与默认协议：`/admin` 上的鉴权对 `/admin/system/*` 自动生效，
// 不需要在每处重复声明。
func (r *Router) Group(prefix string, mw ...Middleware) *Router {
	chain := make([]Middleware, 0, len(r.middleware)+len(mw))
	chain = append(chain, r.middleware...)
	chain = append(chain, mw...)
	return &Router{
		routes:          r.routes, // 共享同一份路由表：子组注册的路由父组同样可见
		middleware:      chain,
		prefix:          r.prefix + normalizePrefix(prefix),
		renderer:        r.currentRenderer(),
		scene:           r.scene,
		defaultProto:    r.defaultProto,
		hasDefaultProto: r.hasDefaultProto,
		trustProxies:    r.trustProxies,
		fallback:        r.fallback, // 兜底与路由表同源：子组声明即全表生效
		hooks:           r.hooks,
		names:           r.names, // 命名索引同源：子组命名的路由父组也能反查
	}
}

func (r *Router) clone() *Router {
	if r == nil {
		return nil
	}
	cp := *r
	if len(r.middleware) > 0 {
		cp.middleware = append([]Middleware(nil), r.middleware...)
	}
	return &cp
}

// Scene 返回绑定了默认场景名的新路由组视图，不修改原 Router 实例。
func (r *Router) Scene(name string) *Router {
	cp := r.clone()
	cp.scene = strings.TrimSpace(name)
	return cp
}

func (r *Router) withProtocol(p Protocol) *Router {
	cp := r.clone()
	cp.defaultProto = p
	cp.hasDefaultProto = true
	return cp
}

// Page 返回默认协议为整页 HTML 的路由组视图，不修改原 Router 实例。
func (r *Router) Page() *Router { return r.withProtocol(ProtocolHTMLPage) }

// Fragment 返回默认协议为局部 HTML 片段的路由组视图，不修改原 Router 实例。
func (r *Router) Fragment() *Router { return r.withProtocol(ProtocolHTMLFragment) }

// JSON 返回默认协议为 JSON 信封的路由组视图，不修改原 Router 实例。
func (r *Router) JSON() *Router { return r.withProtocol(ProtocolJSON) }

// Stream 返回默认协议为字节流的路由组视图，不修改原 Router 实例。
func (r *Router) Stream() *Router { return r.withProtocol(ProtocolStream) }

// SetErrorHandler 注册统一的 ResultHandler 错误出口（装配期调用一次）。
func (r *Router) SetErrorHandler(fn ErrorHandler) {
	if r != nil && r.hooks != nil {
		r.hooks.errorHandler = fn
	}
}

// SetSuccessHandler 注册统一的 web.Success()/SuccessMessage() 出口（装配期调用一次）。
func (r *Router) SetSuccessHandler(fn SuccessHandler) {
	if r != nil && r.hooks != nil {
		r.hooks.successHandler = fn
	}
}

// SetViewPreparer 注册视图数据合并与公共上下文注入器（装配期调用一次）。
func (r *Router) SetViewPreparer(fn ViewPreparer) {
	if r != nil && r.hooks != nil {
		r.hooks.viewPreparer = fn
	}
}

// SetJSONResponder 注册统一 JSON 信封取词与写出器（装配期调用一次）。
func (r *Router) SetJSONResponder(fn JSONResponder) {
	if r != nil && r.hooks != nil {
		r.hooks.jsonResponder = fn
	}
}

func (r *Router) currentRenderer() Renderer {
	if r == nil {
		return nil
	}
	if r.hooks != nil && r.hooks.renderer != nil {
		return r.hooks.renderer
	}
	return r.renderer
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
//
// 参数接受「若干中间件 + 最后一个处理器」的顺序，与存量注册点一致：
// 中间件在前、处理器在最后，处理器可以是 web.Handler 也可以是 func(*web.Ctx)。
// 形参用 any 是为了让迁移期的调用点不必逐条改写；解析在注册期完成，
// 顺序或类型不对会立刻 panic（装配缺陷当场暴露，不留到运行期）。
//
// 返回句柄是为了链式命名：`router.GET("/products/{id}", h).Name("admin.product.show")`；
// 不命名时忽略返回值即可，存量注册点不需要改写。
func (r *Router) GET(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodGet, path, ProtocolHTMLPage, args...)
}
func (r *Router) POST(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodPost, path, ProtocolHTMLPage, args...)
}
func (r *Router) PUT(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodPut, path, ProtocolHTMLPage, args...)
}
func (r *Router) PATCH(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodPatch, path, ProtocolHTMLPage, args...)
}
func (r *Router) DELETE(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodDelete, path, ProtocolHTMLPage, args...)
}
func (r *Router) HEAD(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodHead, path, ProtocolHTMLPage, args...)
}

// Handle 注册一条路由；协议缺省为 ProtocolHTMLPage。
func (r *Router) Handle(method, path string, args ...any) *RouteHandle {
	return r.handleMixed(method, path, ProtocolHTMLPage, args...)
}

// HandleWithProtocol 显式声明响应协议。
func (r *Router) HandleWithProtocol(method, path string, p Protocol, args ...any) *RouteHandle {
	return r.handleMixed(method, path, p, args...)
}

// handleMixed 解析「中间件… + 处理器」并注册。
func (r *Router) handleMixed(method, path string, p Protocol, args ...any) *RouteHandle {
	mws, h, name := r.splitHandlers(path, args)
	return &RouteHandle{router: r, route: r.register(method, path, p, mws, h, name)}
}

// Chain 把「中间件切片 + 处理器」拼成注册参数，供调用点展开成变参。
//
// 存在的意义只有一个：注册方法是 (path, ...any)，而调用点手里是已经拼好的
// []Middleware；没有它就得到处写循环或临时切片。
func Chain(mws []Middleware, h any) []any {
	out := make([]any, 0, len(mws)+1)
	for _, mw := range mws {
		out = append(out, mw)
	}
	return append(out, h)
}

// splitHandlers 把变参拆成中间件、处理器与处理器原始函数名；任何不认识的形状立刻 panic。
//
// 第三个返回值必须在包装成 handlerFunc(...) / wrapResult(...) 之前取：包装闭包是同一个函数，
// 名字里没有源码方法身份，静态对账工具就无法把路由映射回真实处理器。
func (r *Router) splitHandlers(path string, args []any) ([]Middleware, Handler, string) {
	if len(args) == 0 {
		panic("web: 路由 " + path + " 没有处理器")
	}
	last := args[len(args)-1]
	var (
		handler Handler
		name    string
		mws     []Middleware
	)
	wrapResult := func(fn func(*Ctx) (Result, error)) Handler {
		return func(c *Ctx) Result {
			res, err := fn(c)
			if err != nil {
				if c.Written() {
					return nil
				}
				if r != nil && r.hooks != nil && r.hooks.errorHandler != nil {
					r.hooks.errorHandler(c, c.Scene(), err)
					return nil
				}
				// 未装配错误出口时也不把内部错误原文交给前端：状态码按 facing 事实判定，
				// 文案用同状态的归口提示（与 view 的失败模板一致）。
				status := errorStatusOf(err)
				return Err(status, FallbackMessage(status))
			}
			return res
		}
	}
	// 单参数且是中间件形状时，它就是处理器（gin 的 HandlerFunc 既可作中间件也可作处理器）。
	if len(args) == 1 {
		if mw, ok := last.(Middleware); ok {
			fn := mw
			return nil, handlerFunc(fn), funcName(fn)
		}
	}
	switch v := last.(type) {
	case ResultHandler:
		handler, name = wrapResult(v), funcName(v)
	case func(*Ctx) (Result, error):
		handler, name = wrapResult(v), funcName(v)
	case Handler:
		handler, name = v, funcName(v)
	case Middleware:
		// gin 的 HandlerFunc 既是中间件也是处理器：注册末尾的中间件形状按处理器执行。
		handler, name = handlerFunc(v), funcName(v)
	case func(*Ctx):
		handler, name = handlerFunc(v), funcName(v)
	case func(*Ctx) Result:
		handler, name = Handler(v), funcName(v)
	default:
		panic("web: 路由 " + path + " 的最后一个参数不是处理器")
	}
	for _, arg := range args[:len(args)-1] {
		switch v := arg.(type) {
		case Middleware:
			mws = append(mws, v)
		case func(*Ctx):
			// 直接转成 Middleware：包装闭包会丢掉函数身份，协议声明就认不出来了。
			mws = append(mws, Middleware(v))
		default:
			panic("web: 路由 " + path + " 的中间件参数类型不支持")
		}
	}
	return mws, handler, name
}

// register 是唯一的注册出口。name 是注册时刻的原始处理器函数名，为空时回退到包装闭包名。
// 返回注册出来的条目，供链式 .Name(...) / .Fragment() 等就地声明。
func (r *Router) register(method, path string, p Protocol, mws []Middleware, h Handler, name string) *route {
	// 空子路径落回组自身（`group.POST("")` 注册的是组的完整路径，与 gin 一致，
	// 不产生尾斜杠）；根上注册空路径才是 "/"。
	full := r.prefix
	if path != "" {
		full += ensureLeadingSlash(path)
	}
	if full == "" {
		full = "/"
	}
	chain := make([]Middleware, 0, len(r.middleware)+len(mws))
	chain = append(chain, r.middleware...)
	chain = append(chain, mws...)
	// 协议声明可能来自组（`.Page()`/`.JSON()`/`Group("/admin", view.HTMLPage)`）或路由本身，
	// 必须遍历整条链：先组后路由，**不 break**，让路由级声明覆盖组级默认。
	declaredProto := false
	if r.hasDefaultProto {
		p = r.defaultProto
		declaredProto = true
	}
	for _, mw := range chain {
		if declared, ok := protocolOf(mw); ok {
			p = declared
			declaredProto = true
		}
	}
	if name == "" {
		name = handlerName(h)
	}
	rt := &route{
		method:      method,
		pattern:     full,
		segments:    splitSegments(full),
		handler:     h,
		handlerName: name,
		protocol:    p,
		declared:    declaredProto,
		scene:       r.scene,
		middleware:  chain,
	}
	*r.routes = append(*r.routes, rt)
	return rt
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
	segs := strings.Split(trimmed, "/")
	for i, seg := range segs {
		// gin 风格参数（:id、*path）与 Go 1.22 的 {id}/{path...} 等价。
		switch {
		case strings.HasPrefix(seg, ":"):
			segs[i] = "{" + seg[1:] + "}"
		case strings.HasPrefix(seg, "*"):
			segs[i] = "{" + seg[1:] + "...}"
		}
	}
	return segs
}

// matchSegments 段级匹配：静态段逐字比较，`{name}` 捕获单段非空值，
// 末尾的 `{name...}` 吞掉剩余全部段（静态资源挂载用它接住整个子树）。
func matchSegments(pattern []string, actual []string, params map[string]string) bool {
	if n := len(pattern); n > 0 {
		if last := pattern[n-1]; isWildcardSegment(last) {
			if len(actual) < n-1 {
				return false
			}
			for i := 0; i < n-1; i++ {
				if !matchOneSegment(pattern[i], actual[i], params) {
					return false
				}
			}
			if params != nil {
				params[wildcardName(last)] = strings.Join(actual[n-1:], "/")
			}
			return true
		}
	}
	if len(pattern) != len(actual) {
		return false
	}
	for i, seg := range pattern {
		if !matchOneSegment(seg, actual[i], params) {
			return false
		}
	}
	return true
}

func isWildcardSegment(seg string) bool {
	return strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "...}")
}

func wildcardName(seg string) string {
	// 花括号在两端：先去掉结尾的 `}`，再去掉 `...`，否则会剩下 `rest...}`。
	name := strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}")
	return strings.TrimSuffix(name, "...")
}

func matchOneSegment(pattern, actual string, params map[string]string) bool {
	if strings.HasPrefix(pattern, "{") && strings.HasSuffix(pattern, "}") {
		if actual == "" {
			return false
		}
		if params != nil {
			params[strings.TrimSuffix(strings.TrimPrefix(pattern, "{"), "}")] = actual
		}
		return true
	}
	return pattern == actual
}

// Routes 返回已注册路由（按注册顺序），供权限审计与诊断页使用。
func (r *Router) Routes() []RouteInfo {
	out := make([]RouteInfo, 0, len(*r.routes))
	for _, rt := range *r.routes {
		name := rt.handlerName
		if name == "" {
			name = handlerName(rt.handler)
		}
		out = append(out, RouteInfo{Method: rt.method, Path: rt.pattern, Protocol: rt.protocol, Handler: name, Name: rt.name})
	}
	return out
}

// ServeHTTP 实现 http.Handler：匹配、方法分发、协议感知的 404/405。
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	path := cleanPath(req.URL.Path)
	segments := splitSegments(path)
	// 通配路由要能看见原始的 `..` 段：规整后的路径可能已经指向别处，
	// 越界判定由消费方（静态资产等）自己做，路由层不替它静默改写。
	rawSegments := splitSegments(req.URL.Path)

	var (
		pathMatched bool
		allowed     []string
		// HEAD 复用 GET 是兜底语义，不是覆盖语义：显式注册的 HEAD 必须优先，
		// 否则「先注册 GET、后注册 HEAD」的路由表里 HEAD 永远拿不到自己的处理器
		// （gzip 协商那条 HEAD 断言就是撞在这上面）。
		headRoute  *route
		headParams map[string]string
	)
	for _, rt := range *r.routes {
		params := map[string]string{}
		if !matchSegments(rt.segments, segments, params) {
			continue
		}
		pathMatched = true
		if rt.method == req.Method {
			r.dispatch(w, req, rt, params)
			return
		}
		if req.Method == http.MethodHead && rt.method == http.MethodGet && headRoute == nil {
			headRoute, headParams = rt, params
			continue
		}
		allowed = append(allowed, rt.method)
	}
	if headRoute != nil {
		r.dispatch(w, req, headRoute, headParams)
		return
	}

	// 规整后的路径一条都没命中时，再用原始路径试一次：带 `..` 的请求只应该
	// 交给通配段（静态资产）去判越界，不该被路由层悄悄改写成别的合法路由。
	if !pathMatched && len(rawSegments) > 0 {
		if r.tryRawPath(w, req, rawSegments) {
			return
		}
	}

	if pathMatched {
		// 路径存在但方法不匹配：405 + Allow 头，响应体按 Accept/协议回落 JSON。
		sort.Strings(allowed)
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		h := r.fallback.noMethod
		if h == nil {
			h = r.defaultFallback(http.StatusMethodNotAllowed, "method not allowed")
		}
		r.dispatchFallback(w, req, h)
		return
	}
	h := r.fallback.noRoute
	if h == nil {
		h = r.defaultFallback(http.StatusNotFound, "not found")
	}
	r.dispatchFallback(w, req, h)
}

// defaultFallback 是「没声明兜底」时的出口，同样要先走全局中间件链。
//
// 访问守卫、CORS 预检、限流都接在 Use 上：只让声明了 NoRoute 的部署才享受守卫，
// 等于把「未命中路径」留成盲区——`OPTIONS` 预检与任意未知路径都能整条绕过它们
// （AGENTS.md 不变量 1 的 fail closed 口径）。
func (r *Router) defaultFallback(status int, text string) Handler {
	return chainHandler(r.middleware, func(c *Ctx) Result {
		writeFallback(c.Writer(), status, text)
		return nil
	})
}

// tryRawPath 用未规整的路径段再匹配一次，命中即派发并返回 true。
func (r *Router) tryRawPath(w http.ResponseWriter, req *http.Request, rawSegments []string) bool {
	for _, rt := range *r.routes {
		params := map[string]string{}
		if !matchSegments(rt.segments, rawSegments, params) {
			continue
		}
		if rt.method != req.Method && !(req.Method == http.MethodHead && rt.method == http.MethodGet) {
			continue
		}
		r.dispatch(w, req, rt, params)
		return true
	}
	return false
}

// NoRoute 声明未命中路径的处理函数（分组内声明即全表生效）。
// 参数形状与路由注册一致：中间件在前、处理器在最后。
func (r *Router) NoRoute(args ...any) {
	mws, h, _ := r.splitHandlers("(no route)", args)
	r.fallback.noRoute = chainHandler(r.fallbackChain(mws), h)
}

// NoMethod 声明路径存在但方法不匹配的处理函数。
func (r *Router) NoMethod(args ...any) {
	mws, h, _ := r.splitHandlers("(no method)", args)
	r.fallback.noMethod = chainHandler(r.fallbackChain(mws), h)
}

// fallbackChain 按 register 的同一顺序拼兜底处理链：先全局中间件，后声明处中间件。
//
// 404/405 与正常路由共用一条全局链：访问守卫、限流、缓存都在 Use 里接线，
// 只拼声明处的中间件会让这些守卫对**未命中路径**完全失效——受限条目的
// /about/guard.json 会绕过 AccessGuard 直接落到兜底处理器上（AGENTS.md 不变量 1）。
func (r *Router) fallbackChain(mws []Middleware) []Middleware {
	chain := make([]Middleware, 0, len(r.middleware)+len(mws))
	chain = append(chain, r.middleware...)
	chain = append(chain, mws...)
	return chain
}

// Any 为同一路径注册全部常用方法。
func (r *Router) Any(path string, args ...any) {
	for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead} {
		r.Handle(m, path, args...)
	}
}

// SetTrustedProxies 声明是否信任反向代理头（X-Forwarded-For）来推导客户端 IP。
//
// 缺省不信任：伪造请求头就能改 ClientIP 会导致限流与审计被绕过，
// 因此只有部署方明确知道自己在代理后面时才打开。
func (r *Router) SetTrustedProxies(trust bool) { r.trustProxies = trust }

// Renderer 返回当前渲染器（测试里直接调 View 用）。
func (r *Router) Renderer() Renderer { return r.currentRenderer() }

// SetRenderer 设置 HTML 渲染器（装配期调用一次）。
func (r *Router) SetRenderer(renderer Renderer) {
	r.renderer = renderer
	if r.hooks != nil {
		r.hooks.renderer = renderer
	}
}

// Static 把静态目录挂到前缀下（`Router.Static("/static", "public/static")`）。
//
// 走文件服务而不是逐文件注册：静态资源数量随构建产物变化，逐条注册既慢又会
// 让路由审计表被噪声填满。协议声明为 Stream —— 文件是字节流，不参与 HTML 交换。
func (r *Router) Static(prefix, root string) *Router {
	return r.StaticFS(prefix, http.Dir(root))
}

// staticMount 返回挂载段模式与「剥掉组前缀后」的文件服务。
//
// 剥掉的必须是「组前缀 + 挂载前缀」：只看挂载前缀时，组根挂载
// （`Group("/storage").StaticFS("/")`，internal/routers 对 /site、/static、/storage
// 都是这个形状）会算出空串，StripPrefix 空转，FileServer 收到带组前缀的路径，
// 于是每个真实文件都落到 `<root>/storage/...` 上 404——文件明明在 `<root>/...`。
func (r *Router) staticMount(prefix string, fs http.FileSystem) (string, http.Handler) {
	mount := normalizePrefix(prefix) + "/"
	strip := r.prefix + strings.TrimSuffix(mount, "/")
	return mount, http.StripPrefix(strip, http.FileServer(fs))
}

// StaticFile 挂单个文件到路径上（favicon、robots.txt 这类）。
func (r *Router) StaticFile(path, file string) *Router {
	r.HandleWithProtocol(http.MethodGet, path, ProtocolStream, func(c *Ctx) Result {
		http.ServeFile(c.Writer(), c.Request(), file)
		return nil
	})
	return r
}

// StaticFS 把 http.FileSystem 挂到前缀下（目录浏览由 FileSystem 自己决定）。
func (r *Router) StaticFS(prefix string, fs http.FileSystem) *Router {
	if fs == nil {
		return r
	}
	mount, handler := r.staticMount(prefix, fs)
	r.HandleWithProtocol(http.MethodGet, mount+"{path...}", ProtocolStream, func(c *Ctx) Result {
		handler.ServeHTTP(c.Writer(), c.Request())
		return nil
	})
	return r
}

// chainHandler 把中间件与处理器合成一个 Handler（兜底处理没有路由级链）。
func chainHandler(mws []Middleware, h Handler) Handler {
	if len(mws) == 0 {
		return h
	}
	inner := h
	return func(c *Ctx) Result {
		chain := make([]Handler, 0, len(mws)+1)
		for _, mw := range mws {
			m := mw
			chain = append(chain, func(nested *Ctx) Result {
				m(nested)
				return nil
			})
		}
		chain = append(chain, inner)
		c.handlers = chain
		c.index = -1
		c.Next()
		return nil
	}
}

// dispatchFallback 用协议缺省值执行兜底处理函数（未注册路径没有协议声明）。
func (r *Router) dispatchFallback(w http.ResponseWriter, req *http.Request, h Handler) {
	c := newCtx(w, req, ProtocolJSON, r.currentRenderer())
	c.hooks = r.hooks
	if result := h(c); result != nil && !c.Written() {
		_ = result.Render(c)
	}
}

// dispatch 组装中间件链并写出结果。
func (r *Router) dispatch(w http.ResponseWriter, req *http.Request, rt *route, params map[string]string) {
	c := newCtx(w, req, rt.protocol, r.currentRenderer())
	c.protocolDeclared = rt.declared
	c.scene = rt.scene
	c.hooks = r.hooks
	c.Params = params
	c.pattern = rt.pattern

	// 中间件与最终处理器拼成一条顺序链：c.Next() 从当前下标往后推进，
	// 中间件调用 c.Abort() 后链不再前进（与 gin 的中止语义一致）。
	chain := make([]Handler, 0, len(rt.middleware)+1)
	for _, mw := range rt.middleware {
		m := mw
		chain = append(chain, func(inner *Ctx) Result {
			m(inner)
			return nil
		})
	}
	chain = append(chain, rt.handler)
	// 记录注册时的真实中间件身份：包装闭包会丢掉 runtime 名字，
	// 而失败出口要靠名字识别这条路由声明了哪种协议。
	names := make([]string, 0, len(rt.middleware)+1)
	for _, mw := range rt.middleware {
		names = append(names, funcName(mw))
	}
	if rt.handlerName != "" {
		names = append(names, rt.handlerName)
	} else {
		names = append(names, handlerName(rt.handler))
	}
	c.mwNames = names
	c.handlers = chain
	c.index = -1
	c.Next()

	result := c.result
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
		if r.hooks != nil && r.hooks.errorHandler != nil {
			r.hooks.errorHandler(c, "template", err)
			return
		}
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
