package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/web"
)

// benchRateLimit 取一个远高于基准请求数的配额：基准只测放行路径，
// 不让 429 分支（带日志与错误渲染）混进每请求成本。
const benchRateLimit = 1 << 30

// benchRateLimitRouter 建一条最小路由：可选挂上真正的限流中间件。
// 两个基准共用同一台路由器形状，差值就是中间件层的每请求成本。
func benchRateLimitRouter(withMiddleware bool) *web.Router {
	r := web.New(nil)
	h := func(c *web.Ctx) { c.WriteHeader(http.StatusOK) }
	if withMiddleware {
		r.GET("/api/demo", RequestRateLimitMiddleware(benchRateLimit, time.Minute), h)
		return r
	}
	r.GET("/api/demo", h)
	return r
}

// benchServe 用 httptest 走完整 ServeHTTP 链路并发压测。
//
// 每个 goroutine 独占一份请求与 recorder，并用独立客户端 IP：
// 共享请求会与 Ctx 池化的读写撞成数据竞争；共用同一个 key 则所有 goroutine
// 争同一个 rate.Limiter 的互斥锁，测到的是锁争用而不是中间件成本。
func benchServe(b *testing.B, r *web.Router) {
	b.Helper()

	var seq atomic.Int64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		n := seq.Add(1)
		req := httptest.NewRequest(http.MethodGet, "/api/demo", nil)
		req.RemoteAddr = fmt.Sprintf("198.51.100.%d:54321", n%254+1)
		rec := httptest.NewRecorder()

		for pb.Next() {
			rec.Code = http.StatusOK
			rec.Body.Reset()
			r.ServeHTTP(rec, req)
		}
	})
}

// BenchmarkRateLimitMiddleware 测限流中间件包装后的每请求成本
// （路由匹配 + Ctx 池化 + 键拼接 + 令牌桶 + 响应头 + 业务 handler）。
func BenchmarkRateLimitMiddleware(b *testing.B) {
	benchServe(b, benchRateLimitRouter(true))
}

// BenchmarkRouterBaselineNoMiddleware 是同一台路由器的无中间件基线，
// 用它与上一个基准相减得到限流中间件自身的成本。
func BenchmarkRouterBaselineNoMiddleware(b *testing.B) {
	benchServe(b, benchRateLimitRouter(false))
}
