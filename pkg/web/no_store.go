package web

import (
	"net/http"
	"strings"
)

const (
	noStore        = "no-store"
	privateNoStore = "private, no-store"
	strictNoStore  = "no-store, no-cache, must-revalidate, private"
)

// SetNoStore 供仅持有响应头的下载等出口使用。保留更严格的策略，清除 public 和缓存时长。
func SetNoStore(header http.Header) {
	setNoStore(header, noStore)
}

// SetNoCache 用于 SSE 等流式响应设置 no-cache。若上游已声明 no-store、private 或
// must-revalidate，升级为最严格的策略，避免覆写降级。
func SetNoCache(header http.Header) {
	for _, value := range header.Values("Cache-Control") {
		for part := range strings.SplitSeq(value, ",") {
			switch strings.ToLower(strings.TrimSpace(part)) {
			case "no-store", "private", "must-revalidate":
				header.Set("Cache-Control", strictNoStore)
				return
			}
		}
	}
	header.Set("Cache-Control", "no-cache")
}

// AddVary 向 Vary 响应头去重追加字段，避免覆写上游已有的协商头；已存在 * 或同名字段时跳过。
func AddVary(header http.Header, field string) {
	field = strings.TrimSpace(field)
	if field == "" {
		return
	}
	for _, value := range header.Values("Vary") {
		for part := range strings.SplitSeq(value, ",") {
			if token := strings.TrimSpace(part); token == "*" || strings.EqualFold(token, field) {
				return
			}
		}
	}
	header.Add("Vary", field)
}

func setNoStore(header http.Header, policy string) {
	for _, value := range header.Values("Cache-Control") {
		for part := range strings.SplitSeq(value, ",") {
			switch strings.ToLower(strings.TrimSpace(part)) {
			case "private":
				policy = privateNoStore
			case "must-revalidate", "no-cache":
				header.Set("Cache-Control", strictNoStore)
				return
			}
		}
	}
	header.Set("Cache-Control", policy)
}

// NoStore 在绑定、响应或拒绝请求时禁止存储，不改变中间件执行流程。
func (c *Ctx) NoStore() { SetNoStore(c.Header()) }

// PrivateNoStore 对用户专属的响应禁止共享和存储，不推进请求链。
func (c *Ctx) PrivateNoStore() { setNoStore(c.Header(), privateNoStore) }

// NoStore 仅作用于挂载的路由或分组。
func NoStore(c *Ctx) {
	c.NoStore()
	c.Next()
}

// PrivateNoStore 对用户专属的路由或分组声明私有且禁止存储。
func PrivateNoStore(c *Ctx) {
	c.PrivateNoStore()
	c.Next()
}

// StrictNoStore 对需要强制重新验证的响应显式声明最严格的缓存策略。
func StrictNoStore(c *Ctx) {
	c.SetHeader("Cache-Control", strictNoStore)
	c.Next()
}
