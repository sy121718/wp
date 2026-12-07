package middleware

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	rateLimitBucketTTL = 10 * time.Minute
	rateLimitShards    = 32
	rateLimitSweepMin  = time.Minute
)

// KeyLimiter 是基于 golang.org/x/time/rate 的 32 分片令牌桶限流器。
// 分片锁降低多核并发竞争，惰性按分片清扫过期桶（零后台常驻 goroutine 泄漏）。
type KeyLimiter struct {
	ratePerSec rate.Limit
	burst      int
	ttl        time.Duration
	shards     [rateLimitShards]rateShard
}

type rateShard struct {
	mu        sync.Mutex
	buckets   map[string]*rateBucket
	lastSweep time.Time
}

type rateBucket struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// NewKeyLimiter 构造按任意业务/请求键限流的分片令牌桶；参数非法返回 nil（放行）。
func NewKeyLimiter(limit int, window, ttl time.Duration) *KeyLimiter {
	if limit <= 0 || window <= 0 {
		return nil
	}
	if ttl <= 0 {
		ttl = rateLimitBucketTTL
	}
	return &KeyLimiter{
		ratePerSec: rate.Limit(float64(limit) / window.Seconds()),
		burst:      limit,
		ttl:        ttl,
	}
}

// Allow 判断 key 本次是否放行，并返回当前桶内剩余整令牌数。
func (kl *KeyLimiter) Allow(key string) (allowed bool, remaining int) {
	if kl == nil || key == "" {
		return true, 0
	}
	now := time.Now()
	s := &kl.shards[shardIndex(key)]

	s.mu.Lock()
	if s.buckets == nil {
		s.buckets = make(map[string]*rateBucket, 16)
		s.lastSweep = now
	} else if now.Sub(s.lastSweep) >= rateLimitSweepMin {
		cutoff := now.Add(-kl.ttl)
		for k, b := range s.buckets {
			if b.lastSeen.Before(cutoff) {
				delete(s.buckets, k)
			}
		}
		s.lastSweep = now
	}

	b := s.buckets[key]
	if b == nil {
		b = &rateBucket{limiter: rate.NewLimiter(kl.ratePerSec, kl.burst)}
		s.buckets[key] = b
	}
	b.lastSeen = now
	ok := b.limiter.AllowN(now, 1)
	rem := 0
	if ok {
		rem = int(math.Floor(b.limiter.TokensAt(now)))
		if rem < 0 {
			rem = 0
		}
	}
	s.mu.Unlock()
	return ok, rem
}

func shardIndex(key string) uint32 {
	// FNV-1a 32-bit 零分配哈希
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return h & (rateLimitShards - 1)
}

// RequestRateLimitMiddleware 按客户端 IP 和请求路径限流。
func RequestRateLimitMiddleware(limit int, window time.Duration) web.Middleware {
	return rateLimitMiddleware(limit, window, false)
}

// OperationRateLimitMiddleware 让复用同一处理器的路由按客户端 IP 和 HTTP 方法共享配额。
func OperationRateLimitMiddleware(limit int, window time.Duration) web.Middleware {
	return rateLimitMiddleware(limit, window, true)
}

func rateLimitMiddleware(limit int, window time.Duration, byOperation bool) web.Middleware {
	kl := NewKeyLimiter(limit, window, rateLimitBucketTTL)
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
