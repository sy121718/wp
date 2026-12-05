package web

import (
	"net/http"
	"strconv"
	"strings"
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

// GetHeader 读请求头。
func (c *Ctx) GetHeader(name string) string {
	if c.req == nil {
		return ""
	}
	return c.req.Header.Get(name)
}

// SetHeader 写响应头（写出前有效）。
func (c *Ctx) SetHeader(name, value string) {
	c.Header().Set(name, value)
}

// Cookie 读请求里的一个 cookie，缺失返回空串。
func (c *Ctx) Cookie(name string) string {
	if c.req == nil {
		return ""
	}
	if ck, err := c.req.Cookie(name); err == nil {
		return ck.Value
	}
	return ""
}

// SetCookie 写一个响应 cookie（初值由调用方给出，安全属性归中间件声明的策略）。
func (c *Ctx) SetCookie(ck *http.Cookie) {
	if ck == nil {
		return
	}
	http.SetCookie(c.Writer(), ck)
}

// CookieValue 是 Cookie 的兼容别名，便于从 gin 迁移时少改一处阅读节奏。
func (c *Ctx) CookieValue(name string) string { return c.Cookie(name) }

// FullPath 返回命中的路由模式（`/admin/products/{id}`），供日志与审计使用。
func (c *Ctx) FullPath() string { return c.pattern }

// RemoteIP 返回连接对端地址（不经代理头判定）。
func (c *Ctx) RemoteIP() string { return c.ClientIP() }
