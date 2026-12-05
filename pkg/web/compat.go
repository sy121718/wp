package web

import (
	"strconv"
)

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

// Abort 标记本次请求不再继续（中间件用它表示"到此为止"）。
//
// 与 gin 的 Abort 语义一致的部分：后续中间件与最终渲染都不再执行。
// 不一致的部分：这里不提供 AbortWithStatus —— 需要状态码时直接写响应并用
// 返回值表达结果，两种写法混用会让"谁写的响应"变得不可读。
func (c *Ctx) Abort() {
	c.aborted = true
}

// Aborted 报告本次请求是否已被中止。
func (c *Ctx) Aborted() bool { return c.aborted }

// JSON 写一条 JSON 响应（`{code,message,data}` 信封，与其他 JSON 出口同形）。
//
// 迁移期用它替代 `c.JSON(status, gin.H{...})`：形状由底座统一，调用方不再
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
func (c *Ctx) String(status int, body string) {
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
