package middleware

import (
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strconv"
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

func TestOpenAPITokenRateLimitBlocksOverLimitWithRetryAfter(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		enums.ErrRateLimited: {"zh-CN": "请求过于频繁"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	verifier := stubVerifier{tokens: map[string]*OpenAPIIdentity{
		"tok-a": {TokenID: 1, UserID: 42, Scopes: []string{"*"}},
	}}
	engine := web.New(nil)
	engine.Group("/api/v1",
		OpenAPIAuthMiddleware(verifier),
		OpenAPITokenRateLimitMiddleware(2, time.Minute),
	).JSON().GET("/products", func(c *web.Ctx) {
		c.WriteHeader(http.StatusOK)
	})

	call := func(token string) *httptest.ResponseRecorder {
		rq := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
		if token != "" {
			rq.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, rq)
		return rec
	}

	for i := 1; i <= 2; i++ {
		rec := call("tok-a")
		if rec.Code != http.StatusOK {
			t.Fatalf("第 %d 次请求应放行: got=%d body=%s", i, rec.Code, rec.Body.String())
		}
	}

	rec := call("tok-a")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("第 3 次请求应被限流: got=%d want=%d", rec.Code, http.StatusTooManyRequests)
	}
	if rec.Header().Get("RateLimit-Limit") != "2" || rec.Header().Get("RateLimit-Remaining") != "0" {
		t.Fatalf("限流响应头不正确: limit=%q remaining=%q",
			rec.Header().Get("RateLimit-Limit"), rec.Header().Get("RateLimit-Remaining"))
	}
	retryAfter, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil || retryAfter <= 0 {
		t.Fatalf("429 应带正整数 Retry-After: got=%q err=%v", rec.Header().Get("Retry-After"), err)
	}
	var resp response.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("限流响应应为统一 Response JSON: err=%v body=%s", err, rec.Body.String())
	}
	if resp.Code != http.StatusTooManyRequests || resp.Message != "请求过于频繁" {
		t.Fatalf("限流响应内容不正确: code=%d message=%s", resp.Code, resp.Message)
	}
}

// 两个令牌（同一用户）各自独立成桶；同一令牌换 ClientIP 不能刷新配额。
func TestOpenAPITokenRateLimitIsolatesTokensFromClientIPAndUser(t *testing.T) {
	verifier := stubVerifier{tokens: map[string]*OpenAPIIdentity{
		"tok-a": {TokenID: 1, UserID: 42, Scopes: []string{"*"}},
		"tok-b": {TokenID: 2, UserID: 42, Scopes: []string{"*"}},
	}}
	engine := web.New(nil)
	engine.Group("/api/v1",
		OpenAPIAuthMiddleware(verifier),
		OpenAPITokenRateLimitMiddleware(1, time.Minute),
	).JSON().GET("/products", func(c *web.Ctx) {
		c.WriteHeader(http.StatusOK)
	})

	call := func(token, peer string) *httptest.ResponseRecorder {
		rq := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
		rq.RemoteAddr = peer
		rq.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, rq)
		return rec
	}

	if rec := call("tok-a", "192.0.2.1:1000"); rec.Code != http.StatusOK {
		t.Fatalf("令牌 A 首次请求应放行: got=%d", rec.Code)
	}
	// 同一令牌换 IP / 伪造 X-Forwarded-For 仍共用配额。
	forged := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
	forged.RemoteAddr = "198.51.100.9:2000"
	forged.Header.Set("X-Forwarded-For", "203.0.113.7")
	forged.Header.Set("Authorization", "Bearer tok-a")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, forged)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("同一令牌换 IP 不应绕过限流: got=%d want=%d", rec.Code, http.StatusTooManyRequests)
	}
	// 令牌 B 与 A 同用户、同 IP，但桶独立。
	if rec := call("tok-b", "192.0.2.1:1000"); rec.Code != http.StatusOK {
		t.Fatalf("令牌 B 不应受令牌 A 配额影响: got=%d", rec.Code)
	}
	if rec := call("tok-b", "192.0.2.1:1000"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("令牌 B 第二次请求应被限流: got=%d want=%d", rec.Code, http.StatusTooManyRequests)
	}
}

// 401 由鉴权在限流之前返回：无效令牌不消耗桶、不写限流头，令牌桶耗尽后仍返回 401。
func TestOpenAPITokenRateLimitKeepsAuth401Ahead(t *testing.T) {
	verifier := stubVerifier{tokens: map[string]*OpenAPIIdentity{
		"tok-a": {TokenID: 1, UserID: 42, Scopes: []string{"*"}},
	}}
	engine := web.New(nil)
	engine.Group("/api/v1",
		OpenAPIAuthMiddleware(verifier),
		OpenAPITokenRateLimitMiddleware(1, time.Minute),
	).JSON().GET("/products", func(c *web.Ctx) {
		c.WriteHeader(http.StatusOK)
	})

	call := func(token string) *httptest.ResponseRecorder {
		rq := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
		if token != "" {
			rq.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, rq)
		return rec
	}

	for i := 0; i < 3; i++ {
		rec := call("bad-token")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("无效令牌第 %d 次应返回 401: got=%d", i+1, rec.Code)
		}
		if rec.Header().Get("RateLimit-Limit") != "" || rec.Header().Get("RateLimit-Remaining") != "" {
			t.Fatalf("401 不应进入限流器: limit=%q remaining=%q",
				rec.Header().Get("RateLimit-Limit"), rec.Header().Get("RateLimit-Remaining"))
		}
	}
	if rec := call("tok-a"); rec.Code != http.StatusOK {
		t.Fatalf("无效令牌的 401 不应消耗令牌桶: got=%d", rec.Code)
	}
	if rec := call("tok-a"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("有效令牌第二次请求应被限流: got=%d want=%d", rec.Code, http.StatusTooManyRequests)
	}
	if rec := call("bad-token"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("令牌桶耗尽后无效令牌仍应先返回 401: got=%d want=%d", rec.Code, http.StatusUnauthorized)
	}
}
