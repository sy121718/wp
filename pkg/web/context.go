package web

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"

	json "go_wp/pkg/jsonx"
)

// Protocol 声明一条路由的响应协议。
//
// 协议在**注册处**声明，不在请求里猜：同一端点要么给 HTML 要么给 JSON，
// 由路由决定；`Accept`、`HX-Request`、`/api` 前缀都不参与判定。
type Protocol int

const (
	// ProtocolHTMLPage 完整页面（Jet 模板 + 整页壳）。
	ProtocolHTMLPage Protocol = iota
	// ProtocolHTMLFragment 局部片段（HTMX 交换目标或抽屉表单），不带整页壳。
	ProtocolHTMLFragment
	// ProtocolJSON 数据消费者出口（{code,message,data}）。
	ProtocolJSON
	// ProtocolStream 字节流（SSE、下载、编译预览），写出后不再重写。
	ProtocolStream
	// ProtocolAction 仅返回操作消息及安全的字段和批量明细。
	ProtocolAction
)

// ProtocolDeclared 报告这条路由是否在注册处显式声明了响应协议。
//
// GET 的默认协议是 HTML 页面，但那只是缺省值；数据端点没有声明，失败必须走 JSON。
func (c *Ctx) ProtocolDeclared() bool { return c.protocolDeclared }

// SetRenderer 替换本次请求的渲染器。
//
// Router 装配期用 SetRenderer 给整棵树设渲染器；但测试里直接调用
// view.RenderFragment 这类绕过 Router 的渲染入口时，渲染器只能挂在上下文上。
func (c *Ctx) SetRenderer(r Renderer) { c.renderer = r }

// Renderer 返回本次请求绑定的模板渲染器（供 pkg/view 已完成准备的渲染路径直出，避免二次触发 viewPreparer）。
func (c *Ctx) Renderer() Renderer { return c.renderer }

// String 便于日志与诊断页显示。
func (p Protocol) String() string {
	switch p {
	case ProtocolHTMLPage:
		return "html_page"
	case ProtocolHTMLFragment:
		return "html_fragment"
	case ProtocolJSON:
		return "json"
	case ProtocolAction:
		return "action"
	case ProtocolStream:
		return "stream"
	default:
		return "unknown"
	}
}

// Ctx 是一次请求的处理上下文。
//
// 它刻意不提供 gin 式的 `Bind`/`ShouldBind`：绑定只有三个明确入口
// （Form / JSON / Query），各自只读一种来源，编码不符直接报错。
//
// 它同样刻意不提供 Clone/加锁一类的「延长寿命」补丁：Ctx 及其 Params/values/assigned
// 一起归池复用，**不得逃逸出请求生命周期**。请求的 ServeHTTP 一返回，对象就被清空并
// 交给下一个请求，任何在协程、回调、队列 payload 或长生命周期结构体里留存的 `*Ctx`
// （或它内部的 map）都会读到别的请求的数据。需要异步处理时，只在同步段取出字符串、
// 结构体字段这类值，闭包只捕获这些局部值。
type Ctx struct {
	req      *http.Request
	w        *statusWriter
	Params   map[string]string
	renderer Renderer
	values   map[string]any
	assigned Data
	scene    string
	hooks    *routerHooks

	// route 指向注册期绑定的只读路由，避免逐请求复制模板及路径。
	route *route

	// handlers / result / errs 保持连续指针前缀，减小 GC 扫描跨度。
	mwNames  []string
	handlers []Handler
	result   Result
	errs     []error

	// 标量集中置于结构体尾部并紧凑打包 bool，消除对齐空洞（AGENTS / T67-B）。
	Protocol         Protocol
	index            int
	sameSite         http.SameSite
	aborted          bool
	protocolDeclared bool
}

// NewContext 构造一个独立上下文，供测试与后台任务驱动处理器使用。
//
// 正常请求走 Router：协议由路由注册处声明。这里给的缺省协议是 HTMLPage、
// 渲染器为 nil —— 需要渲染的调用方请用 NewContextWith 显式传入。
func NewContext(w http.ResponseWriter, req *http.Request) *Ctx {
	return newCtx(w, req, ProtocolHTMLPage, nil)
}

// NewContextWith 构造带协议与渲染器的上下文。
func NewContextWith(w http.ResponseWriter, req *http.Request, p Protocol, renderer Renderer) *Ctx {
	return newCtx(w, req, p, renderer)
}

func newCtx(w http.ResponseWriter, req *http.Request, p Protocol, renderer Renderer) *Ctx {
	return &Ctx{req: req, w: newStatusWriter(w), Protocol: p, renderer: renderer}
}

// pooledCtx 把 Ctx、statusWriter 与动态路由参数缓冲打包进同一次池化对象：
// 一次 sync.Pool.Get 同时复用三者，且不增加 Ctx 结构体自身大小（守住 TestCtxStructAlignmentAndSize <= 216 字节门禁）。
type pooledCtx struct {
	ctx      Ctx
	sw       statusWriter
	paramBuf map[string]string
}

var ctxPool = sync.Pool{
	New: func() any {
		pc := &pooledCtx{}
		pc.ctx.w = &pc.sw
		return pc
	},
}

func acquireCtx(w http.ResponseWriter, req *http.Request, p Protocol, renderer Renderer) *pooledCtx {
	pc := ctxPool.Get().(*pooledCtx)
	pc.sw = statusWriter{ResponseWriter: w}
	c := &pc.ctx
	c.req = req
	c.w = &pc.sw
	c.Protocol = p
	c.renderer = renderer
	return pc
}

func releaseCtx(pc *pooledCtx) {
	if pc == nil {
		return
	}
	c := &pc.ctx
	c.req = nil
	c.w = &pc.sw
	pc.sw = statusWriter{}
	c.Params = nil
	if len(pc.paramBuf) > 0 {
		clear(pc.paramBuf)
	}
	c.renderer = nil
	if len(c.values) > 0 {
		clear(c.values)
	}
	if len(c.assigned) > 0 {
		clear(c.assigned)
	}
	c.scene = ""
	c.hooks = nil
	c.route = nil
	c.mwNames = nil
	c.handlers = nil
	c.result = nil
	if len(c.errs) > 0 {
		clear(c.errs)
		c.errs = c.errs[:0]
	}
	c.Protocol = ProtocolHTMLPage
	c.index = 0
	c.sameSite = 0
	c.aborted = false
	c.protocolDeclared = false

	ctxPool.Put(pc)
}

// Request 返回原始请求。
func (c *Ctx) Request() *http.Request { return c.req }

// Context 返回请求上下文（渲染与出站调用都以它为准）。
func (c *Ctx) Context() context.Context {
	if c.req == nil {
		return context.Background()
	}
	return c.req.Context()
}

// Writer 返回记录状态码的响应写出器（实现 Unwrap，可穿透 http.ResponseController）。
func (c *Ctx) Writer() http.ResponseWriter { return c.w }

// Written 报告响应头或正文是否已经开始写出。
func (c *Ctx) Written() bool { return c.w.Written() }

// Status 返回已写出的状态码（未写出时为 0）。
func (c *Ctx) Status() int { return c.w.Status() }

// Header 返回响应头（未写出前可改）。
func (c *Ctx) Header() http.Header { return c.w.Header() }

// Param 返回路径参数（`/admin/products/{id}` 里的 id）。
func (c *Ctx) Param(name string) string {
	if c.Params == nil {
		return ""
	}
	return c.Params[name]
}

// Set 在请求作用域存值，供同链后续中间件与渲染读取。
func (c *Ctx) Set(key string, value any) {
	if c.values == nil {
		c.values = map[string]any{}
	}
	c.values[key] = value
}

// Get 读取请求作用域的值。
func (c *Ctx) Get(key string) (any, bool) {
	v, ok := c.values[key]
	return v, ok
}

// GetString 读取字符串值，缺失或类型不符时返回空串。
func (c *Ctx) GetString(key string) string {
	if v, ok := c.values[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// Assign 在本次请求作用域向视图赋值，不涉及任何包级状态。
func (c *Ctx) Assign(key string, val any) {
	if c == nil || key == "" {
		return
	}
	if c.assigned == nil {
		c.assigned = make(Data)
	}
	c.assigned[key] = val
}

// AssignMap 批量向本次请求视图赋值。
func (c *Ctx) AssignMap(m Data) {
	if c == nil || len(m) == 0 {
		return
	}
	if c.assigned == nil {
		c.assigned = make(Data, len(m))
	}
	for k, v := range m {
		c.assigned[k] = v
	}
}

// Assigned 返回本次请求已赋值数据的只读副本。
func (c *Ctx) Assigned() Data {
	if c == nil || len(c.assigned) == 0 {
		return nil
	}
	out := make(Data, len(c.assigned))
	for k, v := range c.assigned {
		out[k] = v
	}
	return out
}

// Scene 返回路由组或路由声明的错误/日志场景名。
func (c *Ctx) Scene() string {
	if c == nil {
		return ""
	}
	return c.scene
}

// SetScene 设置本次请求的场景名（测试或动态路由分流时使用）。
func (c *Ctx) SetScene(scene string) {
	if c != nil {
		c.scene = strings.TrimSpace(scene)
	}
}

func firstViewDataArg(data []any) any {
	if len(data) == 0 {
		return nil
	}
	return data[0]
}

// View 返回整页模板渲染结果，自动合并 c.Assign 数据与可选入参（并由装配层注入公共页面上下文）。
func (c *Ctx) View(tpl string, data ...any) Result {
	return viewResult{template: tpl, assigned: c.Assigned(), data: firstViewDataArg(data)}
}

// ViewStatus 返回带显式 HTTP 状态码的整页模板渲染结果。
func (c *Ctx) ViewStatus(status int, tpl string, data ...any) Result {
	return viewResult{status: status, explicitStatus: status > 0, template: tpl, assigned: c.Assigned(), data: firstViewDataArg(data)}
}

// Fragment 返回局部片段渲染结果，自动合并 c.Assign 数据与可选入参。
func (c *Ctx) Fragment(tpl string, data ...any) Result {
	return viewResult{template: tpl, assigned: c.Assigned(), data: firstViewDataArg(data)}
}

// FragmentStatus 返回带显式 HTTP 状态码的局部片段渲染结果（如 422 表单回显）。
func (c *Ctx) FragmentStatus(status int, tpl string, data ...any) Result {
	return viewResult{status: status, explicitStatus: status > 0, template: tpl, assigned: c.Assigned(), data: firstViewDataArg(data)}
}

// BareView 返回不注入后台导航/权限公共事实的独立模板渲染结果。
func (c *Ctx) BareView(tpl string, data ...any) Result {
	return viewResult{template: tpl, bare: true, assigned: c.Assigned(), data: firstViewDataArg(data)}
}

// Block 返回单文件 Jet 模板具名块的局部渲染结果。
func (c *Ctx) Block(tpl, block string, data ...any) Result {
	return viewResult{template: tpl, blocks: []string{block}, assigned: c.Assigned(), data: firstViewDataArg(data)}
}

// ClientIP 返回客户端地址。
//
// 只有直连 RemoteAddr 命中 server.trusted_proxies 中的可信 CIDR 时才采信
// X-Forwarded-For：从右向左跳过可信代理跳，取第一个不可信地址；否则一律返回直连地址。
// 解析失败或链中含非法地址时 fail closed 回退直连地址，避免被伪造头牵着走。
func (c *Ctx) ClientIP() string {
	if c.req == nil {
		return ""
	}
	remote, ok := parsePeerIP(c.req.RemoteAddr)
	if !ok {
		return c.req.RemoteAddr
	}
	var trusted []netip.Prefix
	if c.hooks != nil {
		trusted = c.hooks.trustedProxies
	}
	if len(trusted) == 0 || !ipInPrefixes(remote, trusted) {
		return remote.String()
	}
	var hops []string
	for _, header := range c.req.Header.Values("X-Forwarded-For") {
		for _, part := range strings.Split(header, ",") {
			if p := strings.TrimSpace(part); p != "" {
				hops = append(hops, p)
			}
		}
	}
	if len(hops) == 0 {
		return remote.String()
	}
	for i := len(hops) - 1; i >= 0; i-- {
		ip, valid := parseForwardedIP(hops[i])
		if !valid {
			return remote.String()
		}
		if ipInPrefixes(ip, trusted) {
			continue
		}
		return ip.String()
	}
	if ip, valid := parseForwardedIP(hops[0]); valid {
		return ip.String()
	}
	return remote.String()
}

// parsePeerIP 解析直连对端地址（net/http 的 RemoteAddr 通常是 ip:port，也可能是裸 IP）。
func parsePeerIP(remoteAddr string) (netip.Addr, bool) {
	raw := strings.TrimSpace(remoteAddr)
	if raw == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddrPort(raw); err == nil {
		return addr.Addr().Unmap(), true
	}
	if addr, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil {
		return addr.Unmap(), true
	}
	return netip.Addr{}, false
}

// parseForwardedIP 解析 X-Forwarded-For 的单个跳（支持 IPv4、IPv6、ip:port、[v6]:port）。
func parseForwardedIP(hop string) (netip.Addr, bool) {
	raw := strings.Trim(strings.TrimSpace(hop), `"`)
	if raw == "" || strings.EqualFold(raw, "unknown") || strings.Contains(raw, "_") {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddrPort(raw); err == nil {
		return addr.Addr().Unmap(), true
	}
	if addr, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil {
		return addr.Unmap(), true
	}
	return netip.Addr{}, false
}

func ipInPrefixes(ip netip.Addr, prefixes []netip.Prefix) bool {
	if !ip.IsValid() {
		return false
	}
	for _, prefix := range prefixes {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// Form 绑定表单请求体（只读 body，urlencoded 与 multipart 都接受）。
//
// 与 pkg/binding.ParseForm 语义一致：非表单编码直接报错，不退回零值。
func (c *Ctx) Form[Req any]() (*Req, error) {
	var req Req
	return &req, c.BindFormInto(&req)
}

// BindJSONInto 把 JSON 请求体绑定到调用方给的变量。
func (c *Ctx) BindJSONInto(dst any) error { return bindJSON(c.req, dst) }

// BindFormInto 把表单请求体绑定到调用方给的变量（已有实例、需要就地回填时用）。
// before 在请求体解析成功后、文件和字段绑定前依次检查原始正文。
func (c *Ctx) BindFormInto(dst any, before ...func(url.Values) error) error {
	return bindForm(c.req, dst, false, before...)
}

// BindQueryInto 把查询串绑定到调用方给的变量（只读查询串，不碰 body）。
func (c *Ctx) BindQueryInto(dst any) error { return bindQuery(c.req, dst) }

// BindJSON 绑定 JSON 请求体（空体报错，不静默得零值）。
//
// 名字带 Bind 前缀是为了和「写出 JSON」的 Ctx.JSON(status, data) 分开：
// 同名方法既读写又写出，读代码时无法一眼判断这次调用有没有碰响应。
func (c *Ctx) BindJSON[Req any]() (*Req, error) {
	var req Req
	if err := bindJSON(c.req, &req); err != nil {
		return &req, err
	}
	return &req, nil
}

// BindQuery 绑定查询串（只读 URL query）。
func (c *Ctx) BindQuery[Req any]() (*Req, error) {
	var req Req
	if err := bindQuery(c.req, &req); err != nil {
		return &req, err
	}
	return &req, nil
}

// writeFallback 写最小 JSON 响应：只用于底座自身产生的 404/405/500 兜底。
//
// 未注册路径没有协议声明，用同一个 JSON 形状回答浏览器与数据消费者，
// 避免出现「未知路径返回整页壳」这种既不是页面也不是数据的第三种形态。
func writeFallback(w http.ResponseWriter, status int, message string) {
	body, err := json.Marshal(struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}{Code: status, Message: message})
	if err != nil {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
