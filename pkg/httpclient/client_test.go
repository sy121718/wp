package httpclient

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/httpclient/ssrf"
	"go_wp/pkg/logger"
)

// TestRejectsForbiddenTargets 环回、私网与云元数据地址在拨号阶段被拒。
func TestRejectsForbiddenTargets(t *testing.T) {
	client := New(Config{})
	defer client.http.CloseIdleConnections()

	for _, target := range []string{
		"http://127.0.0.1/",
		"http://10.1.2.3/",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]/",
	} {
		_, err := client.GetJSON[map[string]any](context.Background(), target)
		if !errors.Is(err, ssrf.ErrForbidden) {
			t.Fatalf("%s 应被 SSRF 拦截, got=%v", target, err)
		}
	}
}

// TestDialRejectsReboundHost 域名解析到私网时被拒（防 DNS 重绑定）。
func TestDialRejectsReboundHost(t *testing.T) {
	original := ssrf.LookupIP
	t.Cleanup(func() { ssrf.LookupIP = original })
	ssrf.LookupIP = func(*net.Resolver, context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("10.0.0.7")}}, nil
	}

	client := New(Config{})
	_, err := client.GetJSON[map[string]any](context.Background(), "http://rebind.example/")
	if !errors.Is(err, ssrf.ErrForbidden) {
		t.Fatalf("重绑定域名应被拒, got=%v", err)
	}
}

// TestRedirectToPrivateBlocked 重定向跳到内网地址时被拒（每一跳重新校验）。
func TestRedirectToPrivateBlocked(t *testing.T) {
	client := New(Config{})
	req, err := http.NewRequest(http.MethodGet, "http://10.0.0.9/internal", nil)
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	if err := client.checkRedirect(req, []*http.Request{req}); !errors.Is(err, ssrf.ErrForbidden) {
		t.Fatalf("重定向到内网应被拒, got=%v", err)
	}
}

// TestRedirectHopLimit 超过最大跳数的重定向被拒。
func TestRedirectHopLimit(t *testing.T) {
	client := New(Config{MaxRedirects: 2})
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/", nil)
	via := []*http.Request{req, req, req}
	if err := client.checkRedirect(req, via); !errors.Is(err, ErrRedirect) {
		t.Fatalf("超过跳数应被拒, got=%v", err)
	}
}

// TestBodyTooLargeIsReported 响应体超过上限时返回 ErrBodyTooLarge。
func TestBodyTooLargeIsReported(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, 4096))
	}))
	defer server.Close()

	client := New(Config{AllowPrivateNet: true, MaxBodyBytes: 100})
	resp, err := client.Do(context.Background(), mustRequest(t, http.MethodGet, server.URL))
	if err != nil {
		t.Fatalf("请求: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if _, err := io.ReadAll(resp.Body); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("超限读取应报 ErrBodyTooLarge, got=%v", err)
	}
}

func TestBodyExactLimitDoesNotError(t *testing.T) {
	payload := make([]byte, 100)
	for i := range payload {
		payload[i] = 'x'
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	client := New(Config{AllowPrivateNet: true, MaxBodyBytes: 100})
	resp, err := client.Do(context.Background(), mustRequest(t, http.MethodGet, server.URL))
	if err != nil {
		t.Fatalf("请求: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("响应体恰好等于上限时不应报 ErrBodyTooLarge, got=%v", err)
	}
	if len(got) != 100 {
		t.Fatalf("期望读取 100 字节，实际 %d", len(got))
	}
}

func TestDoRejectsNilURL(t *testing.T) {
	client := New(Config{})
	if _, err := client.Do(context.Background(), &http.Request{}); err == nil {
		t.Fatal("req.URL 为 nil 时应返回错误而非 panic")
	}
}

func TestSafeDialRejectsIPv6Zone(t *testing.T) {
	original := ssrf.LookupIP
	t.Cleanup(func() { ssrf.LookupIP = original })
	ssrf.LookupIP = func(*net.Resolver, context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34"), Zone: "eth0"}}, nil
	}

	dial := SafeDialContext(nil, false)
	if _, err := dial(context.Background(), "tcp", "zone.example:443"); !errors.Is(err, ssrf.ErrForbidden) {
		t.Fatalf("带 Zone 的 IPv6/IP 解析结果应被拒, got=%v", err)
	}
	if _, err := dial(context.Background(), "tcp", "[fe80::1%eth0]:443"); !errors.Is(err, ssrf.ErrForbidden) {
		t.Fatalf("带 Zone 的字面 IPv6 地址应被拒, got=%v", err)
	}
}

// TestRetryOn429HonorsRetryAfter 429 带 Retry-After 时按指示重试，最终成功。
func TestRetryOn429HonorsRetryAfter(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := New(Config{AllowPrivateNet: true})
	got, err := client.GetJSON[map[string]bool](context.Background(), server.URL)
	if err != nil {
		t.Fatalf("重试后应成功: %v", err)
	}
	if !got["ok"] {
		t.Fatalf("响应不符: %v", got)
	}
	if hits.Load() != 2 {
		t.Fatalf("应请求 2 次, got=%d", hits.Load())
	}
}

// TestRetryOn5xxWithBackoff 5xx 按指数退避重试。
func TestRetryOn5xxWithBackoff(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := New(Config{AllowPrivateNet: true, Retry: RetryPolicy{MaxAttempts: 3, BaseDelay: time.Millisecond}})
	if _, err := client.GetJSON[map[string]bool](context.Background(), server.URL); err != nil {
		t.Fatalf("第三次应成功: %v", err)
	}
	if hits.Load() != 3 {
		t.Fatalf("应请求 3 次, got=%d", hits.Load())
	}
}

// TestPostNotRetriedByDefault 非幂等 POST 默认不重试。
func TestPostNotRetriedByDefault(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := New(Config{AllowPrivateNet: true, Retry: RetryPolicy{MaxAttempts: 3, BaseDelay: time.Millisecond}})
	_, err := client.PostJSON[map[string]string, map[string]any](context.Background(), server.URL, map[string]string{"a": "b"})
	if !errors.Is(err, ErrStatus) {
		t.Fatalf("应返回状态码错误, got=%v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("POST 不应重试, got=%d", hits.Load())
	}
}

// TestPostRetriedWhenMarkedRetryable 显式标记后可重试。
func TestPostRetriedWhenMarkedRetryable(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := New(Config{AllowPrivateNet: true, Retry: RetryPolicy{MaxAttempts: 2, BaseDelay: time.Millisecond}})
	ctx := WithRetryable(context.Background())
	if _, err := client.PostJSON[map[string]string, map[string]bool](ctx, server.URL, map[string]string{"a": "b"}); err != nil {
		t.Fatalf("标记可重试后应成功: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("应请求 2 次, got=%d", hits.Load())
	}
}

// TestBreakerOpenHalfOpenAndRecovery 熔断打开 → 半开探测 → 恢复闭环。
func TestBreakerOpenHalfOpenAndRecovery(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	breaker := NewBreaker(BreakerConfig{Threshold: 2, Cooldown: time.Minute, Clock: func() time.Time { return now }})

	breaker.Record("api.example", errors.New("boom"))
	breaker.Record("api.example", errors.New("boom"))
	if err := breaker.Allow("api.example"); !errors.Is(err, ErrBreakerOpen) {
		t.Fatalf("连续失败后应开路, got=%v", err)
	}
	if got := breaker.State("api.example"); got != "open" {
		t.Fatalf("状态应为 open, got=%s", got)
	}

	now = now.Add(2 * time.Minute)
	if err := breaker.Allow("api.example"); err != nil {
		t.Fatalf("冷却后应放行探测, got=%v", err)
	}
	if err := breaker.Allow("api.example"); !errors.Is(err, ErrBreakerOpen) {
		t.Fatalf("半开只放一个探测, got=%v", err)
	}

	breaker.Record("api.example", nil)
	if err := breaker.Allow("api.example"); err != nil {
		t.Fatalf("探测成功后应恢复, got=%v", err)
	}
	if got := breaker.State("api.example"); got != "closed" {
		t.Fatalf("状态应为 closed, got=%s", got)
	}
}

// TestFakeClientRecordsAndRoutes Fake 桩按 handler 路由并记录出站请求。
func TestFakeClientRecordsAndRoutes(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/users/1", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":"u-1","name":"Ada"}`))
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = w.Write(body)
	})

	fake := NewFakeClient(mux)
	defer fake.Close()

	type user struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	got, err := fake.GetJSON[user](context.Background(), fake.URL("/users/1"))
	if err != nil {
		t.Fatalf("GetJSON: %v", err)
	}
	if got.ID != "u-1" || got.Name != "Ada" {
		t.Fatalf("响应不符: %+v", got)
	}

	if _, err := fake.PostJSON[map[string]string, map[string]string](context.Background(), fake.URL("/echo"), map[string]string{"k": "v"}); err != nil {
		t.Fatalf("PostJSON: %v", err)
	}

	reqs := fake.Requests()
	if len(reqs) != 2 {
		t.Fatalf("应记录 2 次请求, got=%d", len(reqs))
	}
	if reqs[0].Method != http.MethodGet || reqs[0].URL != fake.URL("/users/1") {
		t.Fatalf("第一次请求记录不符: %+v", reqs[0])
	}
	if reqs[1].Method != http.MethodPost || string(reqs[1].Body) != `{"k":"v"}` {
		t.Fatalf("POST 请求体记录不符: %+v", reqs[1])
	}
	last, ok := fake.LastRequest()
	if !ok || last.Method != http.MethodPost {
		t.Fatalf("LastRequest 不符: %+v", last)
	}
}

// TestRequestIDPropagatedFromContext 可信 ctx 的请求号透传给下游。
func TestRequestIDPropagatedFromContext(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	fake := NewFakeClient(mux)
	defer fake.Close()

	ctx := logger.WithRequestID(context.Background(), "req-42")
	if _, err := fake.GetJSON[map[string]any](ctx, fake.URL("/")); err != nil {
		t.Fatalf("请求: %v", err)
	}
	req, _ := fake.LastRequest()
	if req.Header.Get("X-Request-ID") != "req-42" {
		t.Fatalf("应透传 X-Request-ID, got=%q", req.Header.Get("X-Request-ID"))
	}
}

// TestConcurrentDoIsRaceFree 并发请求与熔断记录无竞态。
func TestConcurrentDoIsRaceFree(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	fake := NewFakeClient(mux)
	defer fake.Close()
	fake.breaker = NewBreaker(BreakerConfig{Threshold: 1000})

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := fake.GetJSON[map[string]bool](context.Background(), fake.URL("/")); err != nil {
				t.Errorf("并发请求失败: %v", err)
			}
		}()
	}
	wg.Wait()
}

func mustRequest(t *testing.T, method, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, nil)
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	return req
}
