package web

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
)

// AddError 记录一次处理过程中的错误（中间件与处理器都可调用）。
//
// 与 gin 的 c.AddError(err) 对应：错误只是被**记录**，不改变响应 —— 响应由返回值
// 或显式写出决定，避免"记了错但已经返回 200"这种自相矛盾的状态。
func (c *Ctx) AddError(err error) error {
	if err != nil {
		c.errs = append(c.errs, err)
	}
	return err
}

// Errors 返回本次请求记录的错误（可能为空）。
func (c *Ctx) Errors() []error { return c.errs }

// SetWriter 替换响应写出器的内层（压缩、计数等包装中间件用）。
//
// 状态记录留在底座这一层：包装后的写出器仍然经过这里计数，
// 「已写出后不再重写」的判断不会因为多包一层而失效。
func (c *Ctx) SetWriter(w http.ResponseWriter) {
	c.w.replace(w)
}

// H 把「无返回值、自己写响应」的处理函数包成 Handler。
//
// 这是迁移期（T56）唯一需要的适配：存量处理器都是 `func(c *gin.Context)`，
// 逐个改写成返回 Result 的形态属于另一件事（重写业务出口），不该和「换底座」
// 混在一起做。H 只负责把这样的函数接进链里，不改变它的写出行为。
//
// 写完之后返回 nil 表示「没有额外结果」——dispatch 会因为 c.Written() 为真而
// 不再渲染，也不会把空响应补成 204。
func H(fn func(*Ctx)) Handler {
	return func(c *Ctx) Result {
		fn(c)
		return nil
	}
}

// WriteHeader 写出状态码（尚未写出时生效，重复调用被忽略）。
//
// 注意与 Status() 区分：Status() 是读已写出的状态码，WriteHeader 才是写。
func (c *Ctx) WriteHeader(status int) {
	if status <= 0 || c.Written() {
		return
	}
	c.Writer().WriteHeader(status)
}

// Next 执行链上的下一道处理（中间件用它表示"继续"）。
//
// 顺序模型：链在 dispatch 时拼好，index 指向当前这道；Next 从下一道开始逐道推进。
// 任一道调用 Abort 后推进立即停止，与 gin 的中止语义一致。
func (c *Ctx) Next() {
	c.index++
	for c.index < len(c.handlers) {
		h := c.handlers[c.index]
		if res := h(c); res != nil {
			c.result = res
		}
		if c.aborted {
			return
		}
		c.index++
	}
}

// Abort 标记本次请求不再继续（中间件用它表示"到此为止"）。
//
// 与 gin 的 Abort 语义一致的部分：后续中间件与最终渲染都不再执行。
// 不一致的部分：这里不提供 AbortWithStatus —— 需要状态码时直接写响应并用
// 返回值表达结果，两种写法混用会让"谁写的响应"变得不可读。
func (c *Ctx) Abort() {
	c.aborted = true
}

// GetRawData 读原始请求体（有长度上限）。
func (c *Ctx) GetRawData() ([]byte, error) {
	if c.req == nil || c.req.Body == nil {
		return nil, nil
	}
	const maxRawBody = 32 << 20
	return io.ReadAll(io.LimitReader(c.req.Body, maxRawBody))
}

// File 把磁盘文件作为响应体发出去（与包级 File 同义）。
func (c *Ctx) File(path string) {
	_ = fileResult{path: path}.Render(c)
}

// AbortWithStatus 只写状态码并中止链（响应体留空，交给上层协议决定）。
func (c *Ctx) AbortWithStatus(status int) {
	c.WriteHeader(status)
	c.Abort()
}

// AbortWithStatusJSON 写一条 JSON 错误并中止链。
func (c *Ctx) AbortWithStatusJSON(status int, data any) {
	c.JSON(status, data)
	c.Abort()
}

// Redirect 发起跳转（与包级 Redirect 同义，便于在中间件里直接用）。
func (c *Ctx) Redirect(status int, location string) {
	_ = redirectResult{status: status, location: location}.Render(c)
}

// AbortWith 直接给出这次请求的结果并中止链（鉴权失败、限流命中都用它）。
//
// 与 gin 的 AbortWithStatusJSON 对应，区别是结果仍走协议感知的渲染：
// HTML 路由拿到错误片段，JSON 路由拿到 {code,message,data}。
func (c *Ctx) AbortWith(r Result) {
	if r != nil {
		c.result = r
	}
	c.Abort()
}

// Aborted 报告本次请求是否已被中止。
func (c *Ctx) Aborted() bool { return c.aborted }

// JSON 写一条 JSON 响应（`{code,message,data}` 信封，与其他 JSON 出口同形）。
//
// 迁移期用它替代 `c.JSON(status, map[string]any{...})`：形状由底座统一，调用方不再
// 自己拼信封。
func (c *Ctx) JSON(status int, data any) {
	if c.Written() {
		return
	}
	_ = jsonResult{status: status, data: data}.Render(c)
}

// HTML 用注册的渲染器输出页面或片段（协议已在路由注册处声明）。
func (c *Ctx) HTML(status int, template string, data any) {
	if c.Written() {
		return
	}
	_ = View(status, template, data).Render(c)
}

// String 写纯文本响应。
// String 写纯文本响应；给了格式化参数时按 fmt.Sprintf 组装。
func (c *Ctx) String(status int, body string, values ...any) {
	if len(values) > 0 {
		body = fmt.Sprintf(body, values...)
	}
	if c.Written() {
		return
	}
	c.Header().Set("Content-Type", "text/plain; charset=utf-8")
	c.Header().Set("Content-Length", strconv.Itoa(len(body)))
	c.Writer().WriteHeader(status)
	_, _ = c.Writer().Write([]byte(body))
}

// Bytes 写字节响应（文件名无关的二进制出口）。
func (c *Ctx) Bytes(status int, contentType string, body []byte) {
	if c.Written() {
		return
	}
	if contentType != "" {
		c.Header().Set("Content-Type", contentType)
	}
	c.Header().Set("Content-Length", strconv.Itoa(len(body)))
	c.Writer().WriteHeader(status)
	_, _ = c.Writer().Write(body)
}
