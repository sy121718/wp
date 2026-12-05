package jet

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"sync"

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
	set := jet.NewSet(
		loader,
		jet.DevelopmentMode(isDev),
		jet.WithTemplateNameExtensions([]string{"", ".html"}),
	)

	// 这里只装「与请求无关」的函数：金额、时间、分页窗口等纯显示格式。
	// t 不能装在这里 —— Jet 的 Set 在进程内被所有请求共用，
	// 挂上去的取词函数会绑死一种语言，跨请求必然串。
	injectGlobals(set)
	return &HTMLRender{set: set}
}

// NewJetSetFromLoader 用调用方提供的 loader 构造 Set（含纯显示全局函数）。
func NewJetSetFromLoader(loader Loader, isDev bool, exts []string) *jet.Set {
	set := jet.NewSet(
		loader,
		jet.DevelopmentMode(isDev),
		jet.WithTemplateNameExtensions(exts),
	)
	injectGlobals(set)
	return set
}

type HTMLRender struct {
	set *jet.Set
}

// View 是底座渲染端口：按模板名渲染整页或片段。
//
// 与 gin 的 Instance 相比只差「谁定义模板选择」——这里由调用方直接给名字，
// 不再经过 web.Renderer 的延迟实例化。
func (r *HTMLRender) View(w http.ResponseWriter, req *http.Request, status int, template string, data any) error {
	// 状态码交给 jetInstance 在模板成功执行后才写出：模板失败时必须保持
	// 「未写出」状态，才能让失败出口按 500 兜底；先写 header 会让 200 落地。
	return (&jetInstance{set: r.set, name: template, data: data, status: status}).Render(w)
}

type jetInstance struct {
	set    *jet.Set
	name   string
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
	t, err := i.set.GetTemplate(i.name)
	if err != nil {
		return i.renderError(err)
	}

	// 取词函数只从当前请求携带的渲染上下文来，不从 Set 的全局来。
	// 载体是 ResponseWriter 的包装（见 adminui.HTMLRender / view 的接线），
	// 因为 render.Render 接口只拿得到 http.ResponseWriter。
	// 渲染作用域挂在包装器上，而入口收到的是最外层的状态记录写出器：
	// 沿 Unwrap 链查找，不要求包装顺序固定。
	var vars jet.VarMap
	if scope, ok := renderScopeOf(w); ok {
		vars = scope.VarMap()
	}

	buf := renderBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer releaseRenderBuffer(buf)

	// 请求 context 经 ScopeCarrier 的扩展接口取；模板函数用它读取请求事实
	// （语言、请求 ID、取消信号），点上下文仍是 i.data。
	var reqCtx context.Context
	if carrier, ok := carrierOf[RequestContextCarrier](w); ok {
		reqCtx = carrier.RequestContext()
	}
	if err = t.ExecuteContext(reqCtx, buf, vars, i.data); err != nil {
		return i.renderError(err)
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
