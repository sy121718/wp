// Package web 是控制面 HTTP 出口的极薄底座：路由、协议声明、上下文与结果。
//
// 设计约束（T56-S0）：
//   - 只用 Go 标准库 net/http，不引入第三方路由框架；
//   - 协议由**路由注册处声明**（HTMLPage / HTMLFragment / Action / JSON / Stream），
//     失败输出按声明的协议决定，不按 /api 前缀、Accept 或 HX-Request 猜；
//   - 中间件是 `func(Handler) Handler` 的纯函数链，可嵌套分组继承；
//   - 结果（Result）是「怎么写出这一屏」的声明，写出时机由 Router 统一控制：
//     未写出前错误可改协议输出，写出后一律不再重写（见 response_writer.go）。
//
// 本包不含业务语义、不读数据库、不做取词；渲染通过 Renderer 端口注入，
// 由 pkg/view 在 S1 落地实现。
package web

import (
	"errors"
	"net/http"
	"net/netip"
	"path"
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
	View     ViewBinding
	Method   string
	Path     string
	Protocol Protocol

	// Handler 是这条路由处理器的 runtime 全名（审计与测试断言用）。
	// 必须给名字而不是函数值：注册期处理器已被包成适配闭包，
	// 静态对账依赖源方法名，不能保留包装闭包名。
	Handler string

	// Name 是链式 .Name(...) 声明的路由名；空表示未命名。
	Name string
}

type handlerKind uint8

const (
	resultHandler handlerKind = iota
	actionHandler
	fragmentSuccessHandler
	dataHandler
)

const implicitProtocol Protocol = -1

// route 是编译后的路由条目：段级模式，`{name}` 捕获单段。
type route struct {
	success          successResult
	kind             handlerKind
	explicitProtocol bool // 只记录路由自身声明，模板 block 或 bare 可以细化组级页面默认值。
	bindView         bool
	explicitView     string
	view             ViewBinding
	method           string
	pattern          string
	segments         []string
	handler          Handler
	protocol         Protocol
	// handlerName 是注册时刻处理器函数的 runtime 名字。
	// handler 字段可能是包装闭包，闭包名不指向源码方法，
	// 静态对账工具（cmd/write-contracts）要靠这个名字回映射到真实处理器。
	handlerName string
	// name 是链式 .Name(...) 声明的全局唯一路由名，供 URL 反查。
	name string
	// declared 区分缺省协议和由组、路由、处理器或模板明确的协议。
	declared bool
	// scene 是路由组或路由声明的场景名，供底座 ErrorHandler 归类日志与失败出口。
	scene string
	// apiMeta 是可选 Open API v1 元数据（由链式 .OpenAPI(...) 声明）。
	apiMeta *APIMeta
	// meta 是可选的按路由隔离元数据（如鉴权目标声明），Router 本身不解释其语义。
	meta map[string]any
	// middleware 是注册时刻的中间件链副本：同一路由表被多个分组共享，
	// 链必须跟着路由走，不能在 ServeHTTP 里取当前 Router 的全局链。
	middleware []Middleware
	// 以下字段在 register 注册期一次性预编译，避免热路径每次请求重复分配与反射：
	compiledChain []Handler
	mwNames       []string
	paramNames    []string
	isStatic      bool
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
	// trustedProxies 是显式配置的可信反代 CIDR 集合；为空表示不信任任何代理头。
	trustedProxies []netip.Prefix
}

type Router struct {
	defaults        map[string]any
	routes          *[]*route
	index           *routeIndex
	middleware      []Middleware
	prefix          string
	renderer        Renderer
	scene           string
	defaultProto    Protocol
	hasDefaultProto bool
	successFragment bool
	trustProxies    bool
	fallback        *fallbacks
	hooks           *routerHooks
	// names 是命名路由索引，与 routes 一样共享：子组命名的路由父组同样能反查。
	names *routeNames
	// apiRoutes 是 Open API v1 元数据索引，与 routes 一样共享。
	apiRoutes *apiRegistry
	// default404 / default405 是注册期随 Use() 同步预编译的默认兜底链，ServeHTTP 期间纯只读零分配。
	default404 Handler
	default405 Handler
}

// New 创建路由器；renderer 可为 nil（此时 HTML 协议的错误输出退化为最小片段）。
func New(renderer Renderer) *Router {
	table := make([]*route, 0, 32)
	r := &Router{
		routes:    &table,
		index:     newRouteIndex(),
		renderer:  renderer,
		fallback:  &fallbacks{},
		hooks:     &routerHooks{renderer: renderer},
		names:     &routeNames{index: make(map[string]*route, 32)},
		apiRoutes: newAPIRegistry(),
	}
	r.rebuildDefaultFallbacks()
	return r
}

func (r *Router) rebuildDefaultFallbacks() {
	r.default404 = chainHandler(r.middleware, func(c *Ctx) Result {
		writeFallback(c.Writer(), http.StatusNotFound, "not found")
		return nil
	})
	r.default405 = chainHandler(r.middleware, func(c *Ctx) Result {
		writeFallback(c.Writer(), http.StatusMethodNotAllowed, "method not allowed")
		return nil
	})
}

// Use 追加全局中间件，必须在注册路由之前调用。
func (r *Router) Use(mw ...Middleware) {
	r.middleware = append(r.middleware, mw...)
	r.rebuildDefaultFallbacks()
}

// Group 返回带公共前缀与中间件的子路由。
//
// 子组继承父组中间件、Scene 与默认协议：`/admin` 上的鉴权对 `/admin/system/*` 自动生效，
// 不需要在每处重复声明。
func (r *Router) Group(prefix string, mw ...Middleware) *Router {
	chain := make([]Middleware, 0, len(r.middleware)+len(mw))
	chain = append(chain, r.middleware...)
	chain = append(chain, mw...)
	sub := &Router{
		defaults:        r.defaults,
		routes:          r.routes, // 共享同一份路由表：子组注册的路由父组同样可见
		index:           r.index,  // 共享同一份路由加速索引
		middleware:      chain,
		prefix:          r.prefix + normalizePrefix(prefix),
		renderer:        r.currentRenderer(),
		scene:           r.scene,
		defaultProto:    r.defaultProto,
		hasDefaultProto: r.hasDefaultProto,
		successFragment: r.successFragment,
		trustProxies:    r.trustProxies,
		fallback:        r.fallback, // 兜底与路由表同源：子组声明即全表生效
		hooks:           r.hooks,
		names:           r.names,     // 命名索引同源：子组命名的路由父组也能反查
		apiRoutes:       r.apiRoutes, // Open API 元数据同源：子组声明的路由父组可见
	}
	sub.rebuildDefaultFallbacks()
	return sub
}

// With 返回附加了内联中间件的新子路由视图，不修改原 Router 实例，也不改变路径前缀。
// 适合对单条或少数几条路由挂载局部中间件（如限流、幂等、审计），对齐 chi.Router.With 体验：
//
//	r.With(rateLimitMW).POST("/login", handleLogin)
func (r *Router) With(mw ...Middleware) *Router {
	cp := r.clone()
	if len(mw) > 0 {
		cp.middleware = append(cp.middleware, mw...)
		cp.rebuildDefaultFallbacks()
	}
	return cp
}

// Route 在子前缀上创建独立分组并立即在闭包内声明子路由，返回该子路由。
// 对齐 chi.Router.Route 体验，让嵌套路由树在代码结构上与 URL 层级一一对应：
//
//	r.Route("/admin/orders", func(r *web.Router) {
//	    r.GET("/", h.List)
//	    r.GET("/{id}", h.Show)
//	})
func (r *Router) Route(prefix string, fn func(*Router)) *Router {
	sub := r.Group(prefix)
	if fn != nil {
		fn(sub)
	}
	return sub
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
	if r.successFragment && p != ProtocolHTMLFragment {
		panic("web: 成功片段协议冲突")
	}
	cp.defaultProto = p
	cp.hasDefaultProto = true
	return cp
}

// Page 返回默认协议为整页 HTML 的路由组视图，不修改原 Router 实例。
func (r *Router) Page() *Router { return r.withProtocol(ProtocolHTMLPage) }

// Fragment 返回默认协议为局部 HTML 片段的路由组视图，不修改原 Router 实例。
func (r *Router) Fragment() *Router { return r.withProtocol(ProtocolHTMLFragment) }

// SuccessFragment 显式指定纯操作成功后返回公共 HTML 提示片段。
// 普通 Fragment 仍需视图或显式结果，普通 error 处理器仍使用 Action。
func (r *Router) SuccessFragment() *Router {
	cp := r.Fragment()
	cp.successFragment = true
	return cp
}

// Action 返回默认协议为操作消息的路由组，不改变原路由组。
func (r *Router) Action() *Router { return r.withProtocol(ProtocolAction) }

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

// SetSuccessHandler 注册统一的 操作成功消息 出口（装配期调用一次）。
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
// 最后一个参数是处理器。仅返回 error 对应操作回执，返回 (any,error) 须绑定视图或声明 JSON。
// 处理器也可直接返回 Result 或 (Result,error) 选择特殊出口。类型与协议冲突在注册时拒绝。
//
// 返回句柄是为了链式命名：`router.GET("/products/{id}", h).Name("admin.product.show")`；
// 不命名时忽略返回值即可，存量注册点不需要改写。
func (r *Router) GET(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodGet, path, implicitProtocol, args...)
}
func (r *Router) POST(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodPost, path, implicitProtocol, args...)
}
func (r *Router) PUT(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodPut, path, implicitProtocol, args...)
}
func (r *Router) PATCH(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodPatch, path, implicitProtocol, args...)
}
func (r *Router) DELETE(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodDelete, path, implicitProtocol, args...)
}
func (r *Router) HEAD(path string, args ...any) *RouteHandle {
	return r.handleMixed(http.MethodHead, path, implicitProtocol, args...)
}

// Handle 注册一条路由；协议缺省为 ProtocolHTMLPage。
func (r *Router) Handle(method, path string, args ...any) *RouteHandle {
	return r.handleMixed(method, path, implicitProtocol, args...)
}

// HandleWithProtocol 显式声明响应协议。
func (r *Router) HandleWithProtocol(method, path string, p Protocol, args ...any) *RouteHandle {
	return r.handleMixed(method, path, p, args...)
}

// handleMixed 解析「中间件… + 处理器」并注册。
func (r *Router) handleMixed(method, path string, p Protocol, args ...any) *RouteHandle {
	mws, h, kind := splitHandlers(path, args)
	rh := &RouteHandle{router: r, route: r.register(method, path, p, mws, h, funcName(args[len(args)-1]), kind)}
	for k, v := range r.defaults {
		rh.SetMeta(k, v)
	}
	for _, a := range args {
		if m, ok := a.(RouteMiddleware); ok {
			m.Bind(rh)
		}
	}
	return rh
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

// complete 将控制器返回的错误交给本次请求的统一出口。
func (c *Ctx) complete(result Result, err error) Result {
	if err == nil {
		return result
	}
	if c.Written() {
		return nil
	}
	if c.hooks != nil && c.hooks.errorHandler != nil {
		c.hooks.errorHandler(c, c.Scene(), err)
		return nil
	}
	status := ErrorStatus(err)
	return Err(status, FallbackMessage(status))
}

// splitHandlers 只在注册时分派签名。请求时使用静态类型直接调用，不反射执行。
func splitHandlers(path string, args []any) ([]Middleware, Handler, handlerKind) {
	if len(args) == 0 {
		panic("web: 路由 " + path + " 没有处理器")
	}
	var handler Handler
	var kind handlerKind
	var mws []Middleware
	switch v := args[len(args)-1].(type) {
	case func(*Ctx) error:
		kind = actionHandler
		handler = func(c *Ctx) Result {
			if err := v(c); err != nil {
				return c.complete(nil, err)
			}
			if c.route == nil {
				return c.complete(nil, errors.New("web: 操作未匹配路由"))
			}
			return c.route.success
		}
	case func(*Ctx) (any, error):
		kind = dataHandler
		handler = func(c *Ctx) Result {
			if c.route == nil || c.route.protocol != c.Protocol || (c.Protocol != ProtocolJSON && c.route.view.Template == "") {
				return c.complete(nil, errors.New("web: 数据处理器未绑定视图"))
			}
			return c.complete(c.Respond(v(c)))
		}
	case ResultHandler:
		handler = func(c *Ctx) Result { return c.complete(v(c)) }
	case Handler:
		handler = v
	case Middleware:
		handler = handlerFunc(v)
	case func(*Ctx):
		handler = handlerFunc(v)
	case func(*Ctx) Result:
		handler = Handler(v)
	default:
		panic("web: 路由 " + path + " 的最后一个参数不是处理器")
	}
	for _, arg := range args[:len(args)-1] {
		switch v := arg.(type) {
		case RouteMiddleware:
			mws = append(mws, v.Run)
		case Middleware:
			mws = append(mws, v)
		case func(*Ctx):
			// 直接转成 Middleware：包装闭包会丢掉函数身份，协议声明就认不出来了。
			mws = append(mws, Middleware(v))
		default:
			panic("web: 路由 " + path + " 的中间件参数类型不支持")
		}
	}
	return mws, handler, kind
}

func checkHandlerProtocol(kind handlerKind, p Protocol, path string) {
	if kind == fragmentSuccessHandler && p != ProtocolHTMLFragment || kind == actionHandler && p != ProtocolAction || kind == dataHandler && p != ProtocolHTMLPage && p != ProtocolHTMLFragment && p != ProtocolJSON {
		panic("web: 路由 " + path + " 处理器签名与协议 " + p.String() + " 冲突")
	}
}

// register 是唯一的注册出口。name 是注册时刻的原始处理器函数名。
// 返回注册出来的条目，供链式 .Name(...) / .Fragment() 等就地声明。
func (r *Router) register(method, path string, p Protocol, mws []Middleware, h Handler, name string, kind handlerKind) *route {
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
	// 先取组级默认，再处理路由级中间件和 HandleWithProtocol 的显式协议。
	explicit := p != implicitProtocol
	declaredProto := explicit || r.hasDefaultProto
	if !explicit {
		p = r.defaultProto
	}
	for i, mw := range chain {
		if declared, ok := protocolOf(mw); ok {
			if i < len(r.middleware) && explicit {
				continue
			}
			if i >= len(r.middleware) {
				if explicit && declared != p {
					panic("web: 路由协议冲突 " + full)
				}
				explicit = true
			}
			p, declaredProto = declared, true
		}
	}
	if r.successFragment {
		if kind != actionHandler {
			panic("web: 成功片段只接受 error 处理器 " + full)
		}
		kind = fragmentSuccessHandler
	}
	if kind == actionHandler && !explicit && p == ProtocolHTMLPage {
		p, declaredProto = ProtocolAction, true
	}
	checkHandlerProtocol(kind, p, full)
	if name == "" {
		panic("web: 路由 " + full + " 处理器为空")
	}
	segs := splitSegments(full)
	isStatic := true
	var paramNames []string
	for _, seg := range segs {
		switch {
		case isWildcardSegment(seg):
			isStatic = false
			paramNames = append(paramNames, wildcardName(seg))
		case isParamSegment(seg):
			isStatic = false
			paramNames = append(paramNames, paramSegmentName(seg))
		}
	}
	compiledChain := compileMiddlewareChain(chain, h)
	mwNames := make([]string, 0, len(chain)+1)
	for _, mw := range chain {
		mwNames = append(mwNames, funcName(mw))
	}
	mwNames = append(mwNames, name)

	rt := &route{
		kind: kind, explicitProtocol: explicit,
		method:        method,
		pattern:       full,
		segments:      segs,
		handler:       h,
		handlerName:   name,
		protocol:      p,
		declared:      declaredProto,
		scene:         r.scene,
		middleware:    chain,
		compiledChain: compiledChain,
		mwNames:       mwNames,
		paramNames:    paramNames,
		isStatic:      isStatic,
	}
	*r.routes = append(*r.routes, rt)
	if r.index != nil {
		r.index.add(rt)
	}
	return rt
}

// compileMiddlewareChain 在注册期把中间件与最终处理器预编译成单条顺序执行链，
// 请求热路径上直接复用切片，零分配、零闭包构造。
func compileMiddlewareChain(mws []Middleware, h Handler) []Handler {
	chain := make([]Handler, 0, len(mws)+1)
	for _, mw := range mws {
		m := mw
		chain = append(chain, func(inner *Ctx) Result {
			m(inner)
			return nil
		})
	}
	chain = append(chain, h)
	return chain
}

func cloneRequestWithPath(req *http.Request, cleaned string) *http.Request {
	cp := req.Clone(req.Context())
	cp.URL.Path = cleaned
	cp.URL.RawPath = ""
	return cp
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

func isWildcardSegment(seg string) bool {
	return strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "...}")
}

func wildcardName(seg string) string {
	// 花括号在两端：先去掉结尾的 `}`，再去掉 `...`，否则会剩下 `rest...}`。
	name := strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}")
	return strings.TrimSuffix(name, "...")
}

// MatchRoute 使用与 ServeHTTP 完全相同的静态表 + 前缀树索引反查命中的路由模式，
// 供权限判定与诊断复用，不执行任何中间件或处理器。
func (r *Router) MatchRoute(method, rawPath string) (string, bool) {
	m, ok := r.LookupRoute(method, rawPath)
	return m.Pattern, ok
}

// Routes 返回已注册路由（按注册顺序），供权限审计与诊断页使用。
func (r *Router) Routes() []RouteInfo {
	out := make([]RouteInfo, 0, len(*r.routes))
	for _, rt := range *r.routes {
		out = append(out, RouteInfo{View: rt.view, Method: rt.method, Path: rt.pattern, Protocol: rt.protocol, Handler: rt.handlerName, Name: rt.name})
	}
	return out
}

// ServeHTTP 实现 http.Handler：O(1) 静态查表 + 段级前缀树匹配、方法分发、协议感知的 404/405。
//
// # 路由匹配优先级
//
// 索引由两部分组成：纯静态路径的 O(1) 哈希表（routeIndex.static），含参数的路径的段级
// 前缀树（routeIndex.root）。请求先查静态表，再走前缀树；两者都没有对应方法时按
// 「路径是否命中」区分 405 与 404。
//
// 前缀树按段逐级下降，每一步依次尝试三条优先级（实现见 route_tree.go 的 matchTree）：
//
//	优先级 1 静态子节点（如 /files/special 的 special）
//	优先级 2 单段参数子节点 `{id}`（只匹配非空段）
//	优先级 3 末尾通配子节点 `{path...}`（吞掉剩余整串，允许匹配空剩余段）
//
// 高优先级分支下降后若整条路径都拿不到当前方法的处理器，会回退到下一优先级继续尝试，
// 因此「优先级高」不等于「一路到底」：它只决定同一层里先试哪一支。
//
// 由此产生与「先注册先匹配」的差异：**注册顺序不决定优先级**。先注册
// /files/{path...}、后注册 /files/special，请求 /files/special 仍然命中静态处理器。
// 注册顺序唯一还起作用的地方是同一层同一方法重复注册：注册期不报错、前者保留、后者
// 被遮蔽（routeIndex.add 只在 handler 不存在时写入）。
//
// 同层多个参数名：一层只对应一个参数子节点，参数名不是共享的——每条路由按自己的
// paramNames 组装 Params。因此同一层位置的 GET /x/{a} 与 POST /x/{b} 各自可达、
// 各自捕获到自己的名字；而 GET /x/{a} 与 GET /x/{b} 属同方法重复注册，后者被遮蔽。
//
// 静态表与动态树之间也有一条回退：静态路径存在但方法不匹配（如只注册了
// POST /users/new，而请求是 GET /users/new）时不直接判 405，而是继续在前缀树里找
// 当前方法（如 GET /users/{id}），两侧都没有才汇总 Allow 头返回 405。
//
// HEAD 与 GET：没有显式注册 HEAD 时，HEAD 请求复用同一路径的 GET 处理器（静态表快路径
// 与前缀树两条路径都如此，见 matchResult.headRoute 与 dispatch 的 useHead 参数），
// 状态码与响应头由 GET 处理器决定；显式注册的 HEAD 优先。真机上 net/http 仍会按 HEAD
// 语义丢弃正文，路由层不额外处理正文。
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	rawPath := req.URL.Path
	cleaned := rawPath
	pathDirty := !isCleanPath(rawPath)
	if pathDirty {
		cleaned = cleanPath(rawPath)
	}

	var res matchResult
	r.index.lookup(req.Method, cleaned, &res)

	if res.rt != nil {
		if pathDirty {
			req = cloneRequestWithPath(req, cleaned)
		}
		r.dispatch(w, req, res.rt, &res, false)
		return
	}
	if res.headRoute != nil {
		if pathDirty {
			req = cloneRequestWithPath(req, cleaned)
		}
		r.dispatch(w, req, res.headRoute, &res, true)
		return
	}

	// 规整后的路径一条都没命中且原始路径含 `..`/`.`/`//` 时，再用原始路径试一次：
	// 带 `..` 的请求只应该交给通配段（静态资产）去判越界，不该被路由层悄悄改写成别的合法路由。
	if !res.pathMatched && pathDirty {
		if r.tryRawPath(w, req, rawPath) {
			return
		}
	}

	if res.pathMatched {
		// 路径存在但方法不匹配：405 + Allow 头，响应体按 Accept/协议回落 JSON。
		w.Header().Set("Allow", res.allowedHeader())
		h := r.fallback.noMethod
		if h == nil {
			h = r.default405
		}
		r.dispatchFallback(w, req, h)
		return
	}
	h := r.fallback.noRoute
	if h == nil {
		h = r.default404
	}
	r.dispatchFallback(w, req, h)
}

// tryRawPath 用未规整的原始路径再查一次索引，命中即派发并返回 true。
func (r *Router) tryRawPath(w http.ResponseWriter, req *http.Request, rawPath string) bool {
	var res matchResult
	r.index.lookup(req.Method, rawPath, &res)
	if res.rt != nil {
		r.dispatch(w, req, res.rt, &res, false)
		return true
	}
	if res.headRoute != nil {
		r.dispatch(w, req, res.headRoute, &res, true)
		return true
	}
	return false
}

// NoRoute 声明未命中路径的处理函数（分组内声明即全表生效）。
// 参数形状与路由注册一致：中间件在前、处理器在最后。
func (r *Router) NoRoute(args ...any) {
	mws, h, kind := splitHandlers("(no route)", args)
	if kind != resultHandler {
		panic("web: 兜底路由必须明确响应结果")
	}
	r.fallback.noRoute = chainHandler(r.fallbackChain(mws), h)
}

// NoMethod 声明路径存在但方法不匹配的处理函数。
func (r *Router) NoMethod(args ...any) {
	mws, h, kind := splitHandlers("(no method)", args)
	if kind != resultHandler {
		panic("web: 兜底路由必须明确响应结果")
	}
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

// SetTrustedProxies 配置可信反向代理 CIDR 列表（server.trusted_proxies）。
//
// 缺省不信任任何代理头：伪造 X-Forwarded-For 就能改 ClientIP 会导致限流与审计被绕过。
// 只有直连 RemoteAddr 命中这些 CIDR 时才采信 X-Forwarded-For。非法 CIDR 返回错误。
func (r *Router) SetTrustedProxies(cidrs []string) error {
	parsed := make([]netip.Prefix, 0, len(cidrs))
	for _, raw := range cidrs {
		cidr := strings.TrimSpace(raw)
		if cidr == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			return err
		}
		parsed = append(parsed, prefix.Masked())
	}
	if r.hooks == nil {
		r.hooks = &routerHooks{}
	}
	r.hooks.trustedProxies = parsed
	r.trustProxies = len(parsed) > 0
	return nil
}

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

// chainHandler 把中间件与处理器在注册期预编译成一个 Handler（兜底处理无路由级链）。
func chainHandler(mws []Middleware, h Handler) Handler {
	if len(mws) == 0 {
		return h
	}
	compiled := compileMiddlewareChain(mws, h)
	return func(c *Ctx) Result {
		c.handlers = compiled
		c.index = -1
		c.Next()
		return nil
	}
}

// dispatchFallback 用协议缺省值执行兜底处理函数（未注册路径没有协议声明）。
func (r *Router) dispatchFallback(w http.ResponseWriter, req *http.Request, h Handler) {
	pc := acquireCtx(w, req, ProtocolJSON, r.currentRenderer())
	defer releaseCtx(pc)
	c := &pc.ctx
	c.hooks = r.hooks
	if result := h(c); result != nil && !c.Written() {
		if err := result.Render(c); err != nil && !c.Written() {
			if r.hooks != nil && r.hooks.errorHandler != nil {
				r.hooks.errorHandler(c, "template", err)
				return
			}
			writeFallback(c.Writer(), http.StatusInternalServerError, "internal error")
		}
	}
}

// dispatch 直接执行注册期预编译好的中间件链并写出结果（池化 Ctx + statusWriter + paramBuf）。
func (r *Router) dispatch(w http.ResponseWriter, req *http.Request, rt *route, res *matchResult, useHead bool) {
	pc := acquireCtx(w, req, rt.protocol, r.currentRenderer())
	defer releaseCtx(pc)
	c := &pc.ctx
	c.protocolDeclared = rt.declared
	c.route = rt
	c.scene = rt.scene
	c.hooks = r.hooks
	if len(rt.paramNames) > 0 {
		if pc.paramBuf == nil {
			pc.paramBuf = make(map[string]string, 4)
		}
		res.fillParams(rt, useHead, pc.paramBuf)
		c.Params = pc.paramBuf
	}
	if rt.apiMeta != nil {
		c.Set(apiMetaCtxKey, *rt.apiMeta)
	}
	c.mwNames = rt.mwNames
	c.handlers = rt.compiledChain
	c.index = -1
	c.Next()

	result := c.result
	if c.Written() {
		// 处理函数自己写了响应（流式下载、SSE、提前写出）：正文已发给客户端，
		// 此时再渲染 Result 只会把错误片段追加到合法正文后面。
		return
	}
	if c.Protocol == ProtocolAction {
		// 只接受明确的操作结果，意外返回的业务对象、页面或空结果均不得冒充写入成功。
		switch result.(type) {
		case successResult, errResult:
		default:
			result = Err(http.StatusInternalServerError, FallbackMessage(http.StatusInternalServerError))
		}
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
