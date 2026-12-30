package jet

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"go_wp/pkg/cache"
	"go_wp/pkg/logger"

	jet "go_wp/pkg/view/engine"
)

// Source 是应用装配时提供的模板源。
//
//   - Dir 非空时为磁盘目录（开发模式），或 Release 时的回退目录；
//   - Release 时优先使用 ReleaseLoader（生产 embed 或应用装配的 FS），错误时明确记录并回退 Dir。
type Source struct {
	Dir           string
	ReleaseLoader Loader
}

// RequestContextCarrier 是可选的渲染上下文来源：实现了它的 ResponseWriter
// 会把请求 Go context 交给引擎（Template.ExecuteContext）。
type RequestContextCarrier interface {
	RequestContext() context.Context
}

// 305 个页面全部编译后入口额外占用约 21 MiB。按平均大小为常用入口
// 预留约 3 MiB，用 SIEVE 按访问热度淘汰，实际限制的是模板名数量。
const pageEntryCapacity = 48

// NewJetHTMLRenderWithSource 接受应用装配好的模板源。
//
// 装配方显式给出的 loader（ReleaseLoader）优先：开发期的复合 FS 与生产的 embed
// 都走它，逻辑键一致。没有 loader 时才回退磁盘目录。
func NewJetHTMLRenderWithSource(src Source, isDev bool) *HTMLRender {
	// 任何实例化都意味着「这个进程用 Jet 渲染页面」：顺手登记渲染作用域，
	// 让 pkg/view 根包的出口接上真实引擎（重复调用幂等）。
	InstallRenderScope()
	var loader jet.Loader
	switch {
	case src.ReleaseLoader != nil:
		loader = src.ReleaseLoader
	case isDev:
		loader = jet.NewOSFileSystemLoader(src.Dir)
	default:
		logger.Scene("init").Warn("release 未提供 embed loader，回退磁盘目录")
		loader = jet.NewOSFileSystemLoader(src.Dir)
	}
	// 仅页面渲染器记录次数、慢渲染与最近错误，组件和片段无此开销。
	opts := []jet.Option{jet.DevelopmentMode(isDev), jet.WithRenderHooks(pageRenderStats.Hooks())}
	if !isDev {
		entries := cache.NewLocalCache(cache.LocalOptions[string, *jet.Template]{Capacity: pageEntryCapacity})
		opts = append(opts, jet.WithEntryCache(jet.NewLocalCacheAdapter(entries)))
	}
	set := NewJetSetFromLoader(loader, opts...)
	files, _ := loader.(*FSLoader)
	return &HTMLRender{set: set, stats: pageRenderStats, files: files}
}

// NewJetSetFromLoader 构造页面、组件或片段模板集，允许按完整文件名或省略 .html 后缀查找。
func NewJetSetFromLoader(loader Loader, opts ...jet.Option) *jet.Set {
	set := jet.NewSet(loader, append(opts, jet.WithTemplateNameExtensions([]string{"", ".html"}), WithAdminSugar())...)
	// 全局函数只做显示格式化，请求语言由渲染作用域注入。
	injectGlobals(set)
	return set
}

type HTMLRender struct {
	files *FSLoader
	set   *jet.Set
	// stats 与 Set 上注册的 AfterRender 钩子是同一份统计数据；
	// 仅用于补记入口自己 recover 到的异常。用现成 Set 构造的渲染器为 nil。
	stats *RenderStats
}

// View 是底座渲染端口：按模板名渲染整页或片段。
//
// 与 gin 的 Instance 相比只差「谁定义模板选择」——这里由调用方直接给名字，
// 不再经过 web.Renderer 的延迟实例化。
func (r *HTMLRender) View(w http.ResponseWriter, req *http.Request, status int, template string, data any) error {
	// 状态码交给 jetInstance 在模板成功执行后才写出：模板失败时必须保持
	// 「未写出」状态，才能让失败出口按 500 兜底；先写 header 会让 200 落地。
	return (&jetInstance{set: r.set, stats: r.stats, name: template, data: data, status: status}).Render(w)
}

// Blocks 按给定顺序直出模板里的一个或多个具名 block（实现 web.BlockRenderer）。
func (r *HTMLRender) Blocks(w http.ResponseWriter, req *http.Request, status int, template string, blocks []string, data any) error {
	return (&jetInstance{set: r.set, stats: r.stats, name: template, blocks: blocks, data: data, status: status}).Render(w)
}

type jetInstance struct {
	set    *jet.Set
	stats  *RenderStats
	name   string
	blocks []string
	data   any
	status int
}

func (i *jetInstance) Render(w http.ResponseWriter) (err error) {
	// Jet 会重新抛出部分反射/运行时 panic；同样归为未写出正文的模板失败。
	defer func() {
		if recovered := recover(); recovered != nil {
			err = i.renderError(fmt.Errorf("Jet 执行异常：%v", recovered))
		}
	}()
	// 取词函数只从当前请求携带的渲染上下文来，不从 Set 的全局来。
	// 载体是 ResponseWriter 的包装（见 adminui.HTMLRender / view 的接线），
	// 因为 render.Render 接口只拿得到 http.ResponseWriter。
	// 渲染作用域挂在包装器上，而入口收到的是最外层的状态记录写出器：
	// 沿 Unwrap 链查找，不要求包装顺序固定。
	var vars jet.VarMap
	if scope, ok := renderScopeOf(w); ok {
		vars = scope.VarMap()
	}
	vars = attachRequestVars(vars, i.data)

	buf := renderBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer releaseRenderBuffer(buf)

	// 请求 context 经 ScopeCarrier 的扩展接口取；模板函数用它读取请求事实
	// （语言、请求 ID、取消信号），点上下文仍是 i.data。
	var reqCtx context.Context
	if carrier, ok := carrierOf[RequestContextCarrier](w); ok {
		reqCtx = carrier.RequestContext()
	}
	// 走 Set 的生命周期入口（Resolve → 加载 → BeforeRender → 执行 → AfterRender）：
	// 执行与失败路径与直接 ExecuteContext 完全一致，多出来的是 Set 上注册的
	// 渲染统计钩子；未注册钩子的 Set 在引擎里不进任何钩子分支。
	if len(i.blocks) > 0 {
		err = i.set.RenderBlocksContext(reqCtx, buf, i.name, i.blocks, vars, i.data)
	} else {
		err = i.set.RenderContext(reqCtx, buf, i.name, vars, i.data)
	}
	if err != nil {
		return i.renderError(err)
	}
	// 纯文本模板仍用同一个自动转义引擎，输出前还原该层转义。
	if strings.HasSuffix(i.name, ".txt") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if i.status > 0 {
			w.WriteHeader(i.status)
		}
		_, err = w.Write([]byte(html.UnescapeString(buf.String())))
		return err
	}
	i.WriteContentType(w)
	if i.status > 0 {
		w.WriteHeader(i.status)
	}
	_, err = buf.WriteTo(w)
	return err
}

// maxPooledRenderBuffer 是回池上限：超过这个容量的缓冲不再复用，
// 避免个别超大页面把池长期占成大块常驻内存。
const maxPooledRenderBuffer = 1 << 20 // 1 MiB

// renderBufferPool 复用渲染缓冲：每次渲染都需要一个 bytes.Buffer，
// 单页 HTML 常在 1–64 KiB 区间，池化省掉的是每请求一次的堆分配与 GC 压力。
var renderBufferPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func releaseRenderBuffer(buf *bytes.Buffer) {
	if buf.Cap() <= maxPooledRenderBuffer {
		renderBufferPool.Put(buf)
	}
}

// renderError 不自己写响应。
//
// 这里只记录模板名与原 err 并返回可辨识的错误类型；
// 共享失败出口按路由协议渲染错误 HTML 或数据 JSON，不输出模板路径与内部原文。
//
// 不在这里 http.Error 的理由还有一条：gin 在 Render 返回 err 后会 c.AddError(err) + c.Abort()，
// 若此时已经写过状态行与 text/plain 正文，出口侧就再也改不回来了。
func (i *jetInstance) renderError(err error) error {
	logger.Scene("template").With("template", i.name).Error(err, "页面模板渲染失败")
	// 钩子已经记过加载期/执行期失败；这里再补一次是给入口自己 recover 到的
	// 执行期异常留痕（钩子拿不到它），只写错误摘要、不重复计数。
	i.stats.noteError(i.name, err)
	return &TemplateRenderError{Template: i.name, Err: err}
}

func (i *jetInstance) WriteContentType(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
}

// NewJetHTMLRenderWithSet 用现成的 *jet.Set 构造渲染器。
//
// 存在的理由是测试：坏模板要在 Execute 期失败，而磁盘 loader 在没有文件时
// 早在 GetTemplate 就报错，那是另一条分支。测试用内存 loader 造出真正的执行期失败。
// 生产装配仍走 NewJetHTMLRender。
//
// 现成 Set 上没接渲染统计钩子，所以这里不挂 stats：统计只反映页面渲染器。
func NewJetHTMLRenderWithSet(set *jet.Set) *HTMLRender {
	InstallRenderScope()
	return &HTMLRender{set: set}
}

// InjectGlobalsForTest 给测试用的 Set 补上与生产一致的全局显示函数
// （money / dateTime / pager 等），不含 t —— 它按请求注入。
func InjectGlobalsForTest(set *jet.Set) {
	if set == nil {
		return
	}
	injectGlobals(set)
}

var requestVarKeys = []string{"csrf_token", "canAccess", "resource", "jsVer"}

func attachRequestVars(vars jet.VarMap, data any) jet.VarMap {
	if m, ok := data.(map[string]any); ok {
		for _, key := range requestVarKeys {
			if vars != nil {
				if _, exists := vars[key]; exists {
					continue
				}
			}
			val, exists := m[key]
			if !exists {
				continue
			}
			if vars == nil {
				vars = make(jet.VarMap)
			}
			vars.Set(key, val)
		}
		return vars
	}
	rv := reflect.ValueOf(data)
	for rv.IsValid() && (rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer) {
		if rv.IsNil() {
			return vars
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() || rv.Kind() != reflect.Map || rv.Type().Key().Kind() != reflect.String {
		return vars
	}
	for _, key := range requestVarKeys {
		if vars != nil {
			if _, ok := vars[key]; ok {
				continue
			}
		}
		val := rv.MapIndex(reflect.ValueOf(key))
		if !val.IsValid() || !val.CanInterface() {
			continue
		}
		if vars == nil {
			vars = make(jet.VarMap)
		}
		vars.Set(key, val.Interface())
	}
	return vars
}

// unwrapCarrier 沿 ResponseWriter 包装链查找实现了 T 的那一层。
func carrierOf[T any](w http.ResponseWriter) (T, bool) {
	var zero T
	for i := 0; i < 16 && w != nil; i++ {
		if typed, ok := w.(T); ok {
			return typed, true
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		w = u.Unwrap()
	}
	return zero, false
}

// renderScopeOf 取当前请求的模板取词作用域。
func renderScopeOf(w http.ResponseWriter) (RenderScope, bool) {
	carrier, ok := carrierOf[ScopeCarrier](w)
	if !ok {
		return RenderScope{}, false
	}
	return carrier.RenderScope()
}
