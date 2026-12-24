package web

import (
	"errors"
	"html"
	"io"
	"net/http"

	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
)

// Data 是控制器向视图赋值的键值容器，严格绑定单次请求上下文。
type Data map[string]any

// ResultHandler 是推荐的控制器处理器签名：返回 Result 与 error，由底座统一处理协议出口与失败出口。
type ResultHandler func(c *Ctx) (Result, error)

// ErrorHandler 在控制器返回非 nil error 时由底座调用（按路由声明的协议与 Scene 输出）。
type ErrorHandler func(c *Ctx, scene string, err error)

// SuccessHandler 在控制器返回 web.Success() / web.SuccessMessage() 时由底座调用。
type SuccessHandler func(c *Ctx, key, fallback string, args ...string)

// ViewPreparer 在视图渲染前合并请求期 Assign 数据、视图结构体与共享页面上下文。
type ViewPreparer func(c *Ctx, bare bool, assigned Data, data any) (status int, prepared any)

// JSONResponder 在启用统一响应信封时接管 OK / OKMsg / Created 的取词与写出。
type JSONResponder func(c *Ctx, status int, message string, data any) error

// Result 声明「这次请求要写出什么」。写出由 Router 统一执行，
// 这样状态码、协议与「已写出不重写」的规则只有一处实现。
type Result interface {
	Render(c *Ctx) error
}

// Renderer 是模板渲染端口：由 pkg/view 在切换阶段实现，本包不含 Jet 依赖。
type Renderer interface {
	// View 渲染整页或局部模板；status 由结果决定，模板选择由调用方声明。
	View(w http.ResponseWriter, req *http.Request, status int, template string, data any) error
}

// ErrorRenderer 可选：实现则错误响应走真实错误模板（仍不携带整页壳）；
// 未实现时退化为最小 HTML 片段。
type ErrorRenderer interface {
	ErrorView(w http.ResponseWriter, req *http.Request, status int, message string) error
}

// RendererFunc 让普通函数直接充当 Renderer。
type RendererFunc func(w http.ResponseWriter, req *http.Request, status int, template string, data any) error

// View implements Renderer.
func (f RendererFunc) View(w http.ResponseWriter, req *http.Request, status int, template string, data any) error {
	return f(w, req, status, template, data)
}

// envelope 是数据出口的统一形状：与 pkg/response.Response 同构。
//
// message 由 pkg/response 在切换后填词；本包不取词，故此处留空字符串。
type envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type viewResult struct {
	status         int
	explicitStatus bool
	template       string
	blocks         []string
	bare           bool
	assigned       Data
	data           any
}

// View 渲染整页模板（Jet 由注入的 Renderer 执行）。
func View(status int, template string, data any) Result {
	return viewResult{status: status, explicitStatus: status > 0, template: template, data: data}
}

// Block 渲染单个命名块：局部交换只更新一个区域，不返回整页。
func Block(status int, template string, block string, data any) Result {
	return viewResult{status: status, explicitStatus: status > 0, template: template, blocks: []string{block}, data: data}
}

// Blocks 按顺序渲染多个命名块。
func Blocks(status int, template string, blocks []string, data any) Result {
	return viewResult{status: status, explicitStatus: status > 0, template: template, blocks: blocks, data: data}
}

func (r viewResult) Render(c *Ctx) error {
	if c.renderer == nil {
		return errors.New("web: 渲染端口未注入")
	}
	status := r.status
	data := r.data
	if c.hooks != nil && c.hooks.viewPreparer != nil {
		prepStatus, prepData := c.hooks.viewPreparer(c, r.bare, r.assigned, r.data)
		data = prepData
		if !r.explicitStatus {
			if prepStatus > 0 {
				status = prepStatus
			} else {
				status = http.StatusOK
			}
		}
	} else {
		data = mergeViewData(r.assigned, r.data)
		if !r.explicitStatus && status <= 0 {
			status = http.StatusOK
		}
	}
	if len(r.blocks) > 0 {
		if br, ok := c.renderer.(BlockRenderer); ok {
			return br.Blocks(c.w, c.req, status, r.template, r.blocks, data)
		}
	}
	return c.renderer.View(c.w, c.req, status, r.template, data)
}

func mergeViewData(assigned Data, data any) any {
	if len(assigned) == 0 {
		return data
	}
	if data == nil {
		out := make(map[string]any, len(assigned))
		for k, v := range assigned {
			out[k] = v
		}
		return out
	}
	switch m := data.(type) {
	case map[string]any:
		out := make(map[string]any, len(assigned)+len(m))
		for k, v := range assigned {
			out[k] = v
		}
		for k, v := range m {
			out[k] = v
		}
		return out
	case Data:
		out := make(map[string]any, len(assigned)+len(m))
		for k, v := range assigned {
			out[k] = v
		}
		for k, v := range m {
			out[k] = v
		}
		return out
	default:
		return data
	}
}

// BlockRenderer 可选：按块渲染（支持多块按序输出）。
type BlockRenderer interface {
	Blocks(w http.ResponseWriter, req *http.Request, status int, template string, blocks []string, data any) error
}

type jsonResult struct {
	status  int
	message string
	data    any
	empty   bool
}

// OK 返回 200 + 统一信封。
func OK(data any) Result { return jsonResult{status: http.StatusOK, data: data} }

// OKMsg 返回 200 + 指定消息（消息文本由调用方给出，本包不取词）。
func OKMsg(message string, data any) Result {
	return jsonResult{status: http.StatusOK, message: message, data: data}
}

// Created 返回 201 + 新建对象。
func Created(data any) Result { return jsonResult{status: http.StatusCreated, data: data} }

func (r jsonResult) Render(c *Ctx) error {
	if r.empty {
		c.w.WriteHeader(r.status)
		return nil
	}
	if c.hooks != nil && c.hooks.jsonResponder != nil {
		return c.hooks.jsonResponder(c, r.status, r.message, r.data)
	}
	return writeJSON(c, r.status, envelope{Code: r.status, Message: r.message, Data: r.data})
}

// NoContent 返回 204，无响应体（采集端点等）。
func NoContent() Result { return jsonResult{status: http.StatusNoContent, empty: true} }

type successResult struct {
	key      string
	fallback string
	args     []string
}

// Success 输出写操作默认“操作成功”提示组件。
func Success() Result { return successResult{} }

// Done 仅在写入无错误时输出默认成功提示，失败交给路由的错误出口。
func Done(err error) (Result, error) {
	if err != nil {
		return nil, err
	}
	return Success(), nil
}

// SuccessMessage 输出带明确消息键与兜底文案的写操作成功提示组件。
func SuccessMessage(key, fallback string, args ...string) Result {
	return successResult{key: key, fallback: fallback, args: args}
}

func (r successResult) Render(c *Ctx) error {
	if c.hooks != nil && c.hooks.successHandler != nil {
		c.hooks.successHandler(c, r.key, r.fallback, r.args...)
		return nil
	}
	if c.Protocol == ProtocolAction {
		return fallbackAction(c, http.StatusOK, "操作成功")
	}
	return errors.New("web: 成功出口未装配")
}

type streamResult struct {
	fn func(w io.Writer) error
}

// WriteStream 返回 200 + 由 fn 直接写出的字节流（SSE、下载、编译预览）。
//
// 调用方负责设 Content-Type；写出后底座不再追加任何内容，
// 后续错误按「已写出」处理，不改状态码也不重写正文。
func WriteStream(fn func(w io.Writer) error) Result {
	return streamResult{fn: fn}
}

func (r streamResult) Render(c *Ctx) error {
	if r.fn == nil {
		c.w.WriteHeader(http.StatusOK)
		return nil
	}
	return r.fn(c.w)
}

type errResult struct {
	status  int
	message string
}

// Err 声明一次失败：状态码 + 对外消息事实（不是内部原文）。
func Err(status int, message string) Result {
	return errResult{status: status, message: message}
}

// Render 按路由声明的协议写出失败响应。
//
// 关键约束：HTML 协议只输出局部错误片段，绝不返回整页登录页或整页壳 ——
// 局部交换的失败不能把已编辑的表单替换掉。
func (r errResult) Render(c *Ctx) error {
	switch c.Protocol {
	case ProtocolAction:
		if r.status < 400 || r.status > 599 {
			r.status = http.StatusInternalServerError
		}
		if c.hooks != nil && c.hooks.errorHandler != nil {
			c.hooks.errorHandler(c, c.Scene(), facing.WithStatus(errors.New("web: 操作失败"), r.status))
			return nil
		}
		return fallbackAction(c, r.status, FallbackMessage(r.status))
	case ProtocolJSON:
		return writeJSON(c, r.status, envelope{Code: r.status, Message: r.message})
	case ProtocolStream:
		c.w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		c.w.WriteHeader(r.status)
		_, err := c.w.Write([]byte(r.message))
		return err
	default:
		if er, ok := c.renderer.(ErrorRenderer); ok && c.renderer != nil {
			return er.ErrorView(c.w, c.req, r.status, r.message)
		}
		writeErrorFragment(c, r.status, r.message)
		return nil
	}
}

// writeErrorFragment 写最小错误片段：单个带 data-error 的块，不含 html/head/body。
func writeErrorFragment(c *Ctx, status int, message string) {
	c.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	c.w.WriteHeader(status)
	_, _ = c.w.Write([]byte(`<div class="form-error" data-error>` + html.EscapeString(message) + `</div>`))
}

func fallbackAction(c *Ctx, status int, message string) error {
	c.SetHeader("X-UI-Action", "1")
	c.SetHeader("Cache-Control", "no-store")
	return writeJSON(c, status, envelope{Code: status, Message: message})
}

func writeJSON(c *Ctx, status int, body any) error {
	payload, err := json.MarshalCompat(body)
	if err != nil {
		return err
	}
	c.w.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.w.WriteHeader(status)
	_, err = c.w.Write(payload)
	return err
}

// errorStatusOf 从错误事实里取 HTTP 状态：先看 facing 声明的状态，业务事实按参数错，
// 其余按内部错误。
func errorStatusOf(err error) int {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return http.StatusRequestEntityTooLarge
	}
	if status, ok := facing.StatusOf(err); ok && status > 0 {
		return status
	}
	if fact, ok := facing.FactOf(err); ok && fact.Business {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

// FallbackMessage 是未装配错误出口时按状态给出的归口提示（不含内部错误原文）。
func FallbackMessage(status int) string {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "参数有误，请检查后重试"
	case http.StatusUnauthorized:
		return "登录状态已失效，请重新登录"
	case http.StatusForbidden:
		return "没有执行此操作的权限"
	case http.StatusNotFound:
		return "请求的内容不存在"
	case http.StatusConflict:
		return "数据发生冲突，请检查后重试"
	case http.StatusRequestEntityTooLarge:
		return "请求体过大"
	case http.StatusTooManyRequests:
		return "请求过于频繁，请稍后重试"
	default:
		return "系统内部错误，请稍后重试"
	}
}
