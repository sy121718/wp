package web

import (
	"net"
	"net/http"
	"reflect"
	"runtime"
	"strconv"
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

// QueryDefault 读查询参数，缺失时给出默认值。
func (c *Ctx) QueryDefault(name, fallback string) string {
	if v := c.QueryValue(name); v != "" {
		return v
	}
	return fallback
}

// QueryValues 读多值查询参数（同名重复出现）。
func (c *Ctx) QueryValues(name string) []string {
	if c.req == nil || c.req.URL == nil {
		return nil
	}
	return c.req.URL.Query()[name]
}

// QueryInt 读整型查询参数，缺失或非法时返回 0。
func (c *Ctx) QueryInt(name string) int {
	n, err := strconv.Atoi(c.QueryValue(name))
	if err != nil {
		return 0
	}
	return n
}

// QueryBool 读布尔查询参数（`1`/`true`/`on`/`yes` 视为真）。
func (c *Ctx) QueryBool(name string) bool {
	switch strings.ToLower(c.QueryValue(name)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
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

// HandlerNames 返回本次请求处理链上所有处理器的函数全名（含尚未执行的）。
//
// 中间件用它识别「这条路由声明了什么协议」——比如失败出口要按 HTML 页面/片段
// 分别给模板。名字来自 runtime，比较的是函数身份而不是字符串约定。
func (c *Ctx) HandlerNames() []string {
	if len(c.mwNames) > 0 {
		return c.mwNames
	}
	out := make([]string, 0, len(c.handlers))
	for _, h := range c.handlers {
		out = append(out, funcName(h))
	}
	return out
}

// GetInt64 读取 int64 值，缺失或类型不符时返回 0。
func (c *Ctx) GetInt64(key string) int64 {
	switch v := c.values[key].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

// MustGet 取值并在缺失时 panic（与 gin 同名语义；只用于装配期必然存在的键）。
func (c *Ctx) MustGet(key string) any {
	v, ok := c.values[key]
	if !ok {
		panic("web: 上下文中缺少键 " + key)
	}
	return v
}

// PostFormArray 读表单 body 里的同名多值（复选框、明细行等）。
func (c *Ctx) PostFormArray(name string) []string {
	if c.req == nil {
		return nil
	}
	if err := c.req.ParseMultipartForm(32 << 20); err != nil {
		_ = c.req.ParseForm()
	}
	return c.req.PostForm[name]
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

// RemoteIP 返回连接对端地址（直接解析 RemoteAddr，不信任任何代理头）。
func (c *Ctx) RemoteIP() string {
	if c == nil || c.req == nil {
		return ""
	}
	addr := strings.TrimSpace(c.req.RemoteAddr)
	if addr == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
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
