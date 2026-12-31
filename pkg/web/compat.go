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
	if w == nil || w == http.ResponseWriter(c.w) {
		return
	}
	// AGENTS.md 不变量：SetWriter(wrap(Writers())) 不得成环。
	//
	// 包装者按惯例写 `inner := c.Writer(); c.SetWriter(&Wrap{ResponseWriter: inner})`。
	// 若把 w 直接塞进当前 statusWriter 的写入目标，链就变成
	//   statusWriter → Wrap → statusWriter（Wrap 的 inner 正是它）
	// 之后任何写操作都在两层之间递归直到栈溢出/CPU 打满。
	// 这里换成一个继承状态的新 statusWriter：旧实例留在 Wrap 内部作为内层，
	// 它写的是自己构造时固定的底层，不再回头取 c.w，链因此有界。
	c.w = c.w.replace(w)
}

// WithWriter 仅在 run 期间包装当前写出器。即使处理器 panic，外层恢复中间件
// 也能按原写出器的实际提交状态处理错误，未发出的缓冲内容不算已提交。
func (c *Ctx) WithWriter(w http.ResponseWriter, run func()) {
	original := c.w
	c.SetWriter(w)
	defer func() { c.w = original }()
	run()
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
// 分组、路由中间件和末尾处理器共用一个游标，嵌套 Next 不会重复执行后续处理。
func (c *Ctx) Next() {
	chain := c.chain
	if chain == nil || c.aborted {
		return
	}
	c.index++
	for c.index < len(chain.group) {
		chain.group[c.index].run(c)
		if c.aborted {
			return
		}
		c.index++
	}
	for c.index-len(chain.group) < len(chain.local) {
		chain.local[c.index-len(chain.group)].run(c)
		if c.aborted {
			return
		}
		c.index++
	}
	if c.index == len(chain.group)+len(chain.local) {
		if res := chain.handler(c); res != nil {
			c.result = res
		}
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
	if err := (fileResult{path: path}).Render(c); err != nil {
		_ = c.AddError(err)
	}
}

// AbortWithStatus 只写状态码并中止链（响应体留空，交给上层协议决定）。
func (c *Ctx) AbortWithStatus(status int) {
	c.WriteHeader(status)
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

// JSON 原样序列化 data（与 gin 的 c.JSON 同义：调用方给的形状就是响应形状）。
//
// 统一信封由 JSON 路由的数据处理器输出，固定成功消息通过 OnSuccess 声明。
func (c *Ctx) JSON(status int, data any) {
	if c.Written() {
		return
	}
	if err := writeJSON(c, status, data); err != nil {
		_ = c.AddError(err)
		if !c.Written() {
			writeFallback(c.Writer(), http.StatusInternalServerError, FallbackMessage(http.StatusInternalServerError))
		}
	}
}

// HTML 用注册的渲染器输出页面或片段（协议已在路由注册处声明）。
func (c *Ctx) HTML(status int, template string, data any) {
	if c.Written() {
		return
	}
	// 渲染失败必须进错误链：失败中间件靠 c.Errors() 里的模板错误接管出口。
	// 静默吞掉会让"模板不存在"变成一次空成功（状态码停在 200/204）。
	if err := (viewResult{status: status, template: template, data: data}).Render(c); err != nil {
		c.AddError(err)
	}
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
