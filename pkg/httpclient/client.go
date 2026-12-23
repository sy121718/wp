// Package httpclient 是统一的出站 HTTP 客户端：安全拨号、响应体上限、幂等重试与熔断。
//
// 安全基线（默认开）：
//   - 拨号前解析目标 IP，逐一经 pkg/ssrf 校验，然后**直接拨已校验的具体 IP**，
//     因此 DNS 重绑定拿不到未校验的目标；
//   - 每一跳重定向都重新校验，最多 5 跳；
//   - 不使用环境变量里的代理（Proxy: nil）；
//   - 单次 15s 超时、响应体 10MB 硬上限。
//
// 需要访问内网/本地目标时显式调用 AllowPrivateNet()，这是有意识的降级而不是默认行为。
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

// 默认安全基线。
const (
	DefaultTimeout      = 15 * time.Second
	DefaultMaxBodyBytes = 10 << 20
	DefaultMaxRedirects = 5
)

// 错误。
var (
	ErrBodyTooLarge = errors.New("httpclient: 响应体超过上限")
	ErrRedirect     = errors.New("httpclient: 重定向被拒绝")
	ErrBreakerOpen  = errors.New("httpclient: 目标主机处于熔断状态")
	ErrStatus       = errors.New("httpclient: 非成功状态码")
)

// Config 配置客户端。
type Config struct {
	// Timeout 是单次请求（含读 body）超时，<=0 用 DefaultTimeout。
	Timeout time.Duration
	// MaxBodyBytes 是响应体硬上限，<=0 用 DefaultMaxBodyBytes。
	MaxBodyBytes int64
	// MaxRedirects 是最大重定向跳数，<=0 用 DefaultMaxRedirects；负值表示禁止重定向。
	MaxRedirects int
	// AllowPrivateNet 允许访问环回/私网/链路本地地址（仅限明确可信的内部调用）。
	AllowPrivateNet bool
	// Retry 是重试策略，零值用 DefaultRetryPolicy()。
	Retry RetryPolicy
	// Breaker 按主机熔断；nil 表示不熔断。
	Breaker *Breaker
	// Clock 注入时钟（熔断与退避用）。
	Clock func() time.Time
	// Transport 可选自定义传输（测试替身）；nil 时用安全拨号的默认传输。
	Transport http.RoundTripper
}

// Client 是出站 HTTP 客户端。
type Client struct {
	http         *http.Client
	maxBody      int64
	retry        RetryPolicy
	breaker      *Breaker
	now          func() time.Time
	allowPrivate bool
	maxRedirects int
}

// New 按配置构造客户端。
func New(cfg Config) *Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	maxBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = DefaultMaxBodyBytes
	}
	maxRedirects := cfg.MaxRedirects
	if maxRedirects == 0 {
		maxRedirects = DefaultMaxRedirects
	}
	now := cfg.Clock
	if now == nil {
		now = time.Now
	}

	c := &Client{
		maxBody:      maxBody,
		retry:        cfg.Retry,
		breaker:      cfg.Breaker,
		now:          now,
		allowPrivate: cfg.AllowPrivateNet,
	}

	transport := cfg.Transport
	if transport == nil {
		transport = NewSafeTransport(cfg.AllowPrivateNet, timeout)
	}

	c.http = &http.Client{
		Timeout:       timeout,
		Transport:     transport,
		CheckRedirect: c.checkRedirect,
	}
	if maxRedirects < 0 {
		c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	c.maxRedirects = maxRedirects
	return c
}

// AllowPrivateNet 是构造期的显式声明入口（供 New 的配置复用）。
func (c *Client) AllowPrivateNet() bool { return c.allowPrivate }

// Do 发送请求：应用熔断、重试与响应体上限。
//
// 返回的 response.Body 已被包装成截断型读取器：超过上限时返回 ErrBodyTooLarge。
func (c *Client) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("httpclient: 请求为空或缺少 URL")
	}
	if ctx != nil {
		req = req.WithContext(ctx)
	}
	host := req.URL.Hostname()
	if c.breaker != nil {
		if err := c.breaker.Allow(host); err != nil {
			return nil, err
		}
	}

	attempt := 0
	for {
		next := req.Clone(req.Context())
		if next.Body != nil && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			next.Body = body
		}

		resp, err := c.http.Do(next)
		if c.breaker != nil {
			c.breaker.Record(host, breakerError(resp, err))
		}

		wait, retry := c.retry.plan(attempt, req, resp, err, c.now)
		if !retry {
			if err != nil {
				return nil, err
			}
			return c.limitBody(ctx, resp), nil
		}
		attempt++
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
			_ = resp.Body.Close()
		}
		if err := sleepContext(ctx, wait); err != nil {
			return nil, err
		}
	}
}

// maxRedirects 在构造期写入（保持结构体字段最小）。
func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	if req == nil || req.URL == nil {
		return fmt.Errorf("%w: 目标地址为空", ErrRedirect)
	}
	if c.maxRedirects >= 0 && len(via) > c.maxRedirects {
		return fmt.Errorf("%w: 超过 %d 跳", ErrRedirect, c.maxRedirects)
	}
	if err := checkTarget(req.Context(), req.URL.String(), c.allowPrivate); err != nil {
		return err
	}
	return nil
}

func (c *Client) limitBody(ctx context.Context, resp *http.Response) *http.Response {
	if resp == nil || resp.Body == nil || c.maxBody <= 0 {
		return resp
	}
	resp.Body = &limitedBody{rc: resp.Body, limit: c.maxBody}
	return resp
}

// GetJSON 发起 GET 并解码 JSON 响应。
func (c *Client) GetJSON[R any](ctx context.Context, url string) (R, error) {
	return doJSON[R](ctx, c, http.MethodGet, url, nil)
}

// PostJSON 发起 POST（JSON 请求体）并解码 JSON 响应。
func (c *Client) PostJSON[Req any, R any](ctx context.Context, url string, body Req) (R, error) {
	return doJSON[R](ctx, c, http.MethodPost, url, body)
}

func doJSON[R any](ctx context.Context, client *Client, method, url string, body any) (R, error) {
	var zero R
	if client == nil {
		return zero, errors.New("httpclient: 客户端为空")
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return zero, fmt.Errorf("httpclient: 请求体编码失败: %w", err)
		}
		reader = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return zero, fmt.Errorf("httpclient: 请求构造失败: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	attachRequestID(ctx, req)

	resp, err := client.Do(ctx, req)
	if err != nil {
		return zero, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return zero, fmt.Errorf("%w: %d %s", ErrStatus, resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	if err := json.UnmarshalRead(resp.Body, &zero); err != nil {
		return zero, fmt.Errorf("httpclient: 响应解码失败: %w", err)
	}
	return zero, nil
}

// attachRequestID 把可信 ctx 里的请求号透传给下游，便于链路追踪。
func attachRequestID(ctx context.Context, req *http.Request) {
	if ctx == nil || req.Header.Get("X-Request-ID") != "" {
		return
	}
	if id := logger.RequestIDFrom(ctx); id != "" {
		req.Header.Set("X-Request-ID", id)
	}
}

// limitedBody 在读取超过上限时返回 ErrBodyTooLarge，避免把大响应读进内存。
type limitedBody struct {
	rc       io.ReadCloser
	limit    int64
	consumed int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.limit > 0 && b.consumed >= b.limit {
		// 恰好读满上限时先探测 1 字节：只有底层仍有数据才报 ErrBodyTooLarge，避免误报 EOF。
		var probe [1]byte
		n, err := b.rc.Read(probe[:])
		if n > 0 {
			return 0, ErrBodyTooLarge
		}
		return 0, err
	}
	if b.limit > 0 {
		remaining := b.limit - b.consumed
		if int64(len(p)) > remaining {
			p = p[:remaining]
		}
	}
	n, err := b.rc.Read(p)
	b.consumed += int64(n)
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }

func breakerError(resp *http.Response, err error) error {
	if err != nil {
		return err
	}
	if resp != nil && resp.StatusCode >= 500 {
		return fmt.Errorf("httpclient: 上游 %d", resp.StatusCode)
	}
	return nil
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	if ctx == nil {
		time.Sleep(d)
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// parseRetryAfter 解析 Retry-After（秒数或 HTTP 日期）。
func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 {
			seconds = 0
		}
		return time.Duration(seconds) * time.Second, true
	}
	if when, err := http.ParseTime(value); err == nil {
		d := when.Sub(now)
		if d < 0 {
			d = 0
		}
		return d, true
	}
	return 0, false
}
