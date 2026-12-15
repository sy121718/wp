package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/web"
)

// 限流键使用路由模式（FullPath）而不是真实路径：动态路由随机段不能绕过配额。
func TestRateLimitKeyUsesRoutePattern(t *testing.T) {
	r := web.New(nil)
	r.GET("/things/{id}", RequestRateLimitMiddleware(1, 60_000_000_000), func(c *web.Ctx) web.Result {
		return nil
	})
	req1 := httptest.NewRequest(http.MethodGet, "/things/1", nil)
	req1.RemoteAddr = "203.0.113.10:1111"
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusNoContent {
		t.Fatalf("首次请求应放行: got=%d", w1.Code)
	}
	req2 := httptest.NewRequest(http.MethodGet, "/things/2", nil)
	req2.RemoteAddr = "203.0.113.10:1111"
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("不同动态段共享同一模式配额，第二次应 429: got=%d", w2.Code)
	}
}
