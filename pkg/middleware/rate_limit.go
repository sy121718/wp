package middleware

import (
	"math"
	"net/http"
	"path"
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
	return rateLimitMiddleware(limit, window, func(c *web.Ctx) string {
		if isStaticAssetRequest(c) {
			return ""
		}
		path := c.FullPath()
		if path == "" {
			// 未命中任何路由（404/405 兜底）：共享一个占位键，避免随机路径打爆桶表。
			path = "__noroute__"
		}
		return c.ClientIP() + "|" + path
	})
}

// OperationRateLimitMiddleware 让复用同一处理器的路由按客户端 IP 和 HTTP 方法共享配额。
func OperationRateLimitMiddleware(limit int, window time.Duration) web.Middleware {
	return rateLimitMiddleware(limit, window, func(c *web.Ctx) string {
		return c.ClientIP() + "|" + c.Request().Method
	})
}

const (
	// OpenAPIRateLimit 是每个已认证 Open API 令牌默认的每分钟配额，覆盖全部 /api/v1 端点。
	//
	// 取值依据：与全站默认限流口径 120 次/1 分钟一致（config/snapshot.go 的
	// defaultServerConfig、config.yaml 的 server.rate_limit_limit、docs/seo-traffic.md
	// 「HTTP 限流」），也是被移除的 /mcp 单端点 60 次/分钟的两倍；令牌桶预置 120 个令牌，
	// 足够机器批量调用与 AI 工具循环的突发，持续速率 2 次/秒仍给令牌滥用设了上限。
	OpenAPIRateLimit = 120

	// OpenAPIRateLimitWindow 是 OpenAPIRateLimit 的统计窗口。
	OpenAPIRateLimitWindow = time.Minute
)

// OpenAPITokenRateLimitMiddleware 按已认证令牌（OpenAPIIdentity.TokenID）限流。
//
// 同一令牌跨全部 /api/v1 路由共享一个桶，不同令牌（即使属于同一用户）各自独立；
// 桶键不含 ClientIP，换出口 IP 不能刷新配额。必须挂在 OpenAPIAuthMiddleware 之后：
// 401/令牌 scope 403 在鉴权阶段提前返回，不进入限流、不消耗桶；未注入身份时直接放行，
// 不退回按 IP 共桶。桶表仍由 pkg/ratelimit 的分片硬上限保护。
func OpenAPITokenRateLimitMiddleware(limit int, window time.Duration) web.Middleware {
	return rateLimitMiddleware(limit, window, func(c *web.Ctx) string {
		id := OpenAPIIdentityOf(c)
		if id == nil {
			return ""
		}
		if id.TokenID > 0 {
			return "openapi:token:" + strconv.FormatInt(id.TokenID, 10)
		}
		if id.UserID > 0 {
			return "openapi:user:" + strconv.FormatInt(id.UserID, 10)
		}
		return ""
	})
}

// rateLimitMiddleware 按 keyOf 返回的键限流；空键表示本次请求不参与限流。
func rateLimitMiddleware(limit int, window time.Duration, keyOf func(*web.Ctx) string) web.Middleware {
	kl := ratelimit.NewKeyLimiter(limit, window, ratelimit.BucketTTL)
	if kl == nil {
		return func(c *web.Ctx) {
			c.Next()
		}
	}
	limitHeader := strconv.Itoa(limit)
	retryAfterHeader := strconv.Itoa(retryAfterSeconds(limit, window))

	return func(c *web.Ctx) {
		key := keyOf(c)
		if key == "" {
			c.Next()
			return
		}

		allowed, remaining := kl.Allow(key)
		h := c.Writer().Header()
		h.Set("RateLimit-Limit", limitHeader)
		h.Set("RateLimit-Remaining", strconv.Itoa(remaining))

		if !allowed {
			h.Set("Retry-After", retryAfterHeader)
			logger.Scene("middleware").Warn("请求触发限流，已返回 429")
			view.FailStatus(c, http.StatusTooManyRequests, "rate-limit", facing.New(enums.ErrRateLimited))
			c.Abort()
			return
		}

		c.Next()
	}
}

// retryAfterSeconds 返回被拒后再次放行所需等待的整数秒数：令牌按 limit/window 匀速回填，
// 最多一个令牌回填周期即可攒够 1 个令牌，向上取整且不小于 1 秒。
func retryAfterSeconds(limit int, window time.Duration) int {
	secs := int(math.Ceil(window.Seconds() / float64(limit)))
	if secs < 1 {
		return 1
	}
	return secs
}

func isStaticAssetRequest(c *web.Ctx) bool {
	if c == nil || c.Request() == nil || c.Request().URL == nil {
		return false
	}
	cleaned := path.Clean("/" + strings.TrimPrefix(c.Request().URL.Path, "/"))
	return strings.HasPrefix(cleaned, "/static/") || strings.HasPrefix(cleaned, "/storage/")
}
