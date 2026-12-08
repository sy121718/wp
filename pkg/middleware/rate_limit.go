package middleware

import (
	"net"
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
		ip := remoteIPOnly(req.RemoteAddr)
		var key string
		if byOperation {
			key = ip + "|" + req.Method
		} else {
			key = ip + "|" + req.URL.Path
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

// remoteIPOnly 仅从 RemoteAddr 剥离端口，不信任可伪造的 X-Forwarded-For 头。
func remoteIPOnly(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil && host != "" {
		return host
	}
	return remoteAddr
}

func isStaticAssetRequest(c *web.Ctx) bool {
	if c == nil || c.Request() == nil || c.Request().URL == nil {
		return false
	}
	path := c.Request().URL.Path
	return strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/storage/")
}
