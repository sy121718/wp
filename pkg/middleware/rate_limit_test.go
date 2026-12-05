package middleware

import (
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go_wp/pkg/enums"
	"go_wp/pkg/i18n"
	"go_wp/pkg/response"

	"go_wp/pkg/web"
)

func TestRequestRateLimitBlocksOverLimit(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		enums.ErrRateLimited: {"zh-CN": "请求过于频繁"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	engine := web.New(nil)
	engine.GET("/api/demo", RequestRateLimitMiddleware(2, time.Minute), func(c *web.Ctx) {
		c.WriteHeader(http.StatusOK)
	})

	for i := 1; i <= 2; i++ {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/demo", nil)
		engine.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("第 %d 次请求应放行: got=%d want=%d", i, recorder.Code, http.StatusOK)
		}
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/demo", nil)
	engine.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("第 3 次请求应被限流: got=%d want=%d", recorder.Code, http.StatusTooManyRequests)
	}
	var resp response.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("限流响应应为统一 Response JSON: err=%v body=%s", err, recorder.Body.String())
	}
	if resp.Code != http.StatusTooManyRequests || resp.Message != "请求过于频繁" {
		t.Fatalf("限流响应内容不正确: code=%d message=%s", resp.Code, resp.Message)
	}
}

func TestRequestRateLimitIgnoresForwardedFor(t *testing.T) {
	engine := web.New(nil)
	engine.GET("/api/demo", RequestRateLimitMiddleware(1, time.Minute), func(c *web.Ctx) {
		c.WriteHeader(http.StatusOK)
	})

	first := httptest.NewRecorder()
	engine.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/api/demo", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("首次请求应放行: got=%d want=%d", first.Code, http.StatusOK)
	}

	forged := httptest.NewRequest(http.MethodGet, "/api/demo", nil)
	forged.Header.Set("X-Forwarded-For", "203.0.113.7")
	second := httptest.NewRecorder()
	engine.ServeHTTP(second, forged)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("伪造 X-Forwarded-For 不应绕过限流: got=%d want=%d", second.Code, http.StatusTooManyRequests)
	}
}

func TestRequestRateLimitInstancesAreIndependent(t *testing.T) {
	first := web.New(nil)
	first.GET("/a", RequestRateLimitMiddleware(1, time.Minute), func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	second := web.New(nil)
	second.GET("/b", RequestRateLimitMiddleware(1, time.Minute), func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })

	recorder := httptest.NewRecorder()
	first.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/a", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("实例 A 首次请求应放行: got=%d", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	first.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/a", nil))
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("实例 A 第二次请求应被限流: got=%d want=%d", recorder.Code, http.StatusTooManyRequests)
	}

	recorder = httptest.NewRecorder()
	second.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/b", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("实例 B 与 A 计数应相互独立: got=%d want=%d", recorder.Code, http.StatusOK)
	}
}

func TestOperationRateLimitSharesOnlySameClientMethodAndInstance(t *testing.T) {
	engine := web.New(nil)
	ok := func(c *web.Ctx) {
		if c.Request().URL.Path != c.FullPath() {
			t.Fatalf("限流不得改变业务处理器获取的路径：%s", c.Request().URL.Path)
		}
		c.WriteHeader(http.StatusNoContent)
	}
	operation := OperationRateLimitMiddleware(2, time.Hour)
	engine.POST("/save", operation, ok)
	engine.POST("/ui/save", operation, ok)
	engine.PUT("/save", operation, ok)
	engine.POST("/publish", OperationRateLimitMiddleware(2, time.Hour), ok)
	ordinary := RequestRateLimitMiddleware(2, time.Hour)
	engine.POST("/first", ordinary, ok)
	engine.POST("/second", ordinary, ok)

	// 用成功请求的剩余配额核对分桶；同一客户端更换连接端口不算另一份配额。
	for _, tc := range []struct{ method, path, peer, remaining string }{
		{http.MethodPost, "/save", "192.0.2.1:1000", "1"},
		{http.MethodPost, "/ui/save", "192.0.2.1:1001", "0"},
		{http.MethodPut, "/save", "192.0.2.1:1000", "1"},
		{http.MethodPost, "/save", "192.0.2.2:1000", "1"},
		{http.MethodPost, "/publish", "192.0.2.1:1000", "1"},
		{http.MethodPost, "/first", "192.0.2.1:1000", "1"},
		{http.MethodPost, "/second", "192.0.2.1:1000", "1"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.RemoteAddr = tc.peer
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if got := rec.Header().Get("RateLimit-Remaining"); rec.Code != http.StatusNoContent || got != tc.remaining {
			t.Fatalf("%s %s (%s): status=%d remaining=%q, want 204/%s", tc.method, tc.path, tc.peer, rec.Code, got, tc.remaining)
		}
	}
}

func TestRequestRateLimitSkipsInvalidParams(t *testing.T) {
	engine := web.New(nil)
	engine.GET("/api/demo", RequestRateLimitMiddleware(0, time.Minute), func(c *web.Ctx) {
		c.WriteHeader(http.StatusOK)
	})

	for i := 1; i <= 3; i++ {
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/demo", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("非法参数下所有请求应放行: 第 %d 次 got=%d", i, recorder.Code)
		}
	}
}
