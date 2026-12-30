package web

import (
	"net/http"
	"reflect"
	"runtime"
	"strings"
	"time"
)

// 这里只补「读请求事实」的最小访问器。
//
// 刻意不提供 gin 的 Bind* / GetInt* / GetStringMap* 那一族：绑定只有 Form/JSON/Query
// 三个入口，请求作用域的值只走 Set/Get，读取时由调用方自己断言类型。
// 一旦在这里长出一套 gin 风格的类型化 getter，迁移完就会变成新的历史包袱。

// QueryValue 读一个查询参数（只读 URL query，不合并表单）。
func (c *Ctx) QueryValue(name string) string {
	if c.req == nil || c.req.URL == nil {
		return ""
	}
	return c.req.URL.Query().Get(name)
}

// PostFormValue 读一个已提交的表单字段（只读 body，不合并查询串）。
//
// 与 PostForm 同义，命名带 Value 是为了和「绑定整张表单」的 Form[Req]() 区分。
func (c *Ctx) PostFormValue(name string) string {
	if c.req == nil {
		return ""
	}
	return c.req.PostFormValue(name)
}

// SetRequest 替换当前请求对象（中间件注入请求级上下文时用）。
//
// gin 时代这一步是直接给 c.Request 赋值；这里保留同样的能力，但不鼓励就地改
// 上下文 —— 需要一个新 ctx 时先 WithContext 构造新 *http.Request 再换进来。
func (c *Ctx) SetRequest(req *http.Request) {
	if req != nil {
		c.req = req
	}
}

// GetHeader 读请求头。
func (c *Ctx) GetHeader(name string) string {
	if c.req == nil {
		return ""
	}
	return c.req.Header.Get(name)
}

// RequestOrigin 按当前请求与可信代理协议头推出请求来源（scheme://host）。
func (c *Ctx) RequestOrigin() string {
	if c == nil || c.req == nil {
		return ""
	}
	host := strings.TrimSpace(c.req.Host)
	if host == "" {
		return ""
	}
	scheme := "http"
	if c.req.TLS != nil {
		scheme = "https"
	}
	if proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto")); proto != "" {
		first, _, _ := strings.Cut(proto, ",")
		switch strings.ToLower(strings.TrimSpace(first)) {
		case "http", "https":
			scheme = strings.ToLower(strings.TrimSpace(first))
		}
	}
	return scheme + "://" + host
}

// SetHeader 写响应头（写出前有效）。
func (c *Ctx) SetHeader(name, value string) {
	c.Header().Set(name, value)
}

// Cookie 读请求里的一个 cookie（与 http.Request().Cookie 同形，缺失返回错误）。
func (c *Ctx) Cookie(name string) (string, error) {
	if c.req == nil {
		return "", http.ErrNoCookie
	}
	ck, err := c.req.Cookie(name)
	if err != nil {
		return "", err
	}
	return ck.Value, nil
}

// SetCookie 写一个响应 cookie。
//
// 参数顺序沿用 HTTP 语义顺序：名字、值、有效期、路径、域、Secure、HttpOnly。
// SameSite 由 SetSameSite 单独给 —— 它是独立策略，不该挤进位置参数。
func (c *Ctx) SetCookie(name, value string, maxAge int, path, domain string, secure, httpOnly bool) {
	http.SetCookie(c.Writer(), &http.Cookie{
		Name:     name,
		Value:    value,
		MaxAge:   maxAge,
		Path:     path,
		Domain:   domain,
		Secure:   secure,
		HttpOnly: httpOnly,
		SameSite: c.sameSite,
	})
}

// SetSameSite 设置后续 SetCookie 的 SameSite 策略。
func (c *Ctx) SetSameSite(s http.SameSite) { c.sameSite = s }

// WriteCookie 写一个完整的 *http.Cookie（需要 SameSite/Expires 等细节时用它）。
func (c *Ctx) WriteCookie(ck *http.Cookie) {
	if ck == nil {
		return
	}
	http.SetCookie(c.Writer(), ck)
}

// CookieValue 读 cookie 值，缺失时返回空串（不关心错误时用它）。
func (c *Ctx) CookieValue(name string) string {
	v, err := c.Cookie(name)
	if err != nil {
		return ""
	}
	return v
}

// HandlerNames 返回包括未执行处理器在内的名称快照。检查单个标记用 HasHandler。
func (c *Ctx) HandlerNames() []string {
	chain := c.chain
	if chain == nil {
		return []string{}
	}
	out := make([]string, 0, len(chain.group)+len(chain.local)+1)
	for _, step := range chain.group {
		out = append(out, step.name)
	}
	for _, step := range chain.local {
		out = append(out, step.name)
	}
	return append(out, chain.handlerName)
}

// HasHandler 按函数全名从链尾查找处理器，不为每个请求拼接完整名称数组。
func (c *Ctx) HasHandler(name string) bool {
	chain := c.chain
	if chain == nil {
		return false
	}
	if chain.handlerName == name {
		return true
	}
	for i := len(chain.local) - 1; i >= 0; i-- {
		if chain.local[i].name == name {
			return true
		}
	}
	for i := len(chain.group) - 1; i >= 0; i-- {
		if chain.group[i].name == name {
			return true
		}
	}
	return false
}

// GetBool 读取布尔值，缺失或类型不符时返回 false。
func (c *Ctx) GetBool(key string) bool {
	if v, ok := c.values[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

// Deadline / Done / Err / Value 让 *Ctx 直接满足 context.Context。
//
// 请求上下文本身就是这一层最自然的 ctx：handler 里 c 既能取参数也能往下传，
// 不必在每个调用点写 c.Context()。值仍归 http.Request 的 context。
func (c *Ctx) Deadline() (time.Time, bool) {
	if c.req == nil {
		return time.Time{}, false
	}
	return c.req.Context().Deadline()
}

// Done 转发请求上下文的取消信号。
func (c *Ctx) Done() <-chan struct{} {
	if c.req == nil {
		return nil
	}
	return c.req.Context().Done()
}

// Err 转发请求上下文的取消原因。
func (c *Ctx) Err() error {
	if c.req == nil {
		return nil
	}
	return c.req.Context().Err()
}

// Value 转发请求上下文里的值。
func (c *Ctx) Value(key any) any {
	if c.req == nil {
		return nil
	}
	return c.req.Context().Value(key)
}

// FullPath 返回命中的路由模式（`/admin/products/{id}`），供日志与审计使用。
func (c *Ctx) FullPath() string {
	if c.route == nil {
		return ""
	}
	return c.route.pattern
}

// funcName 返回任意函数值的 runtime 全名。
func funcName(fn any) string {
	if fn == nil {
		return ""
	}
	v := reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		return ""
	}
	if f := runtime.FuncForPC(v.Pointer()); f != nil {
		return f.Name()
	}
	return ""
}
