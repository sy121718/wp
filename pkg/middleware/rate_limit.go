package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/ratelimit"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// RequestRateLimitMiddleware 按客户端 IP 和请求路径限流。
func RequestRateLimitMiddleware(limit int, window time.Duration) web.Middleware {
	return rateLimitMiddleware(limit, window, false)
}

// OperationRateLimitMiddleware 让复用同一处理器的路由按客户端 IP 和 HTTP 方法共享配额。
func OperationRateLimitMiddleware(limit int, window time.Duration) web.Middleware {
	return rateLimitMiddleware(limit, window, true)
}

func rateLimitMiddleware(limit int, window time.Duration, byOperation bool) web.Middleware {
	kl := ratelimit.NewKeyLimiter(limit, window, ratelimit.BucketTTL)
	if kl == nil {
		return func(c *web.Ctx) {
			c.Next()
		}
	}
	limitHeader := strconv.Itoa(limit)

	return func(c *web.Ctx) {
		if !byOperation && isStaticAssetRequest(c) {
			c.Next()
			return
		}

		req := c.Request()
		ip := c.ClientIP()
		path := c.FullPath()
		if path == "" {
			// 未命中任何路由（404/405 兜底）：共享一个占位键，避免随机路径打爆桶表。
			path = "__noroute__"
		}
		var key string
		if byOperation {
			key = ip + "|" + req.Method
		} else {
			key = ip + "|" + path
		}

		allowed, remaining := kl.Allow(key)
		h := c.Writer().Header()
		h.Set("RateLimit-Limit", limitHeader)
		h.Set("RateLimit-Remaining", strconv.Itoa(remaining))

		if !allowed {
			logger.Scene("middleware").Warn("请求触发限流，已返回 429")
			view.FailStatus(c, http.StatusTooManyRequests, "rate-limit", facing.New(enums.ErrRateLimited))
			c.Abort()
			return
		}

		c.Next()
	}
}

func isStaticAssetRequest(c *web.Ctx) bool {
	if c == nil || c.Request() == nil || c.Request().URL == nil {
		return false
	}
	path := c.Request().URL.Path
	return strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/storage/")
}
