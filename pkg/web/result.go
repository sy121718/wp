package web

import (
	"errors"
	"html"
	"io"
	"net/http"

	json "go_wp/pkg/jsonx"
)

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
	status   int
	template string
	blocks   []string
	data     any
}

// View 渲染整页模板（Jet 由注入的 Renderer 执行）。
func View(status int, template string, data any) Result {
	return viewResult{status: status, template: template, data: data}
}

// Block 渲染单个命名块：局部交换只更新一个区域，不返回整页。
func Block(status int, template string, block string, data any) Result {
	return viewResult{status: status, template: template, blocks: []string{block}, data: data}
}

// Blocks 按顺序渲染多个命名块。
func Blocks(status int, template string, blocks []string, data any) Result {
	return viewResult{status: status, template: template, blocks: blocks, data: data}
}

func (r viewResult) Render(c *Ctx) error {
	if c.renderer == nil {
		return errors.New("web: 渲染端口未注入")
	}
	if len(r.blocks) > 0 {
		if br, ok := c.renderer.(BlockRenderer); ok {
			return br.Blocks(c.w, c.req, r.status, r.template, r.blocks, r.data)
		}
	}
	return c.renderer.View(c.w, c.req, r.status, r.template, r.data)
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
	return writeJSON(c, r.status, envelope{Code: r.status, Message: r.message, Data: r.data})
}

// NoContent 返回 204，无响应体（采集端点等）。
func NoContent() Result { return jsonResult{status: http.StatusNoContent, empty: true} }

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
