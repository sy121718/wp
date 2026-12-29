package captcha

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"go_wp/pkg/facing"
)

const turnstileOK = `{"success":true,"hostname":"admin.example.org","action":"admin_login","error-codes":[]}`

type turnstileTransport func(*http.Request) (*http.Response, error)

func (fn turnstileTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	return fn(req)
}

func turnstileFixture(t *testing.T, server *miniredis.Miniredis, transport turnstileTransport) *Turnstile {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1, ContextTimeoutEnabled: true})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	checker, err := NewTurnstile("site", "test-secret", "Admin.Example.org", client)
	if err != nil {
		t.Fatal(err)
	}
	checker.client = turnstileClient(transport)
	return checker
}

func turnstileReply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Location": []string{"https://unexpected.example.org/"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestTurnstileConfig(t *testing.T) {
	disabled, err := NewTurnstile("", "", "", nil)
	if err != nil || disabled != nil || disabled.SiteKey() != "" {
		t.Fatal("默认应关闭")
	}
	if _, err := NewTurnstile("site", "test-secret", "example.org", nil); err == nil {
		t.Fatal("缺少 Redis 不得启用")
	}
	for _, tc := range [][3]string{{"site", "", "example.org"}, {"", "test-secret", "example.org"}, {"site", "test-secret", ""}, {"test-secret", "test-secret", "example.org"}, {"site", "test-secret", "*.example.org"}, {"site", "test-secret", "admin.example.org:8000"}, {"site", "test-secret", "https://example.org"}, {"site", "test-secret", "user@example.org"}, {"site", "test-secret", "admin..org"}} {
		if _, err := NewTurnstile(tc[0], tc[1], tc[2], &redis.Client{}); err == nil || strings.Contains(err.Error(), "test-secret") {
			t.Fatal("配置缺失、格式错误或密钥泄露", err)
		}
	}
}

func TestTurnstileValidatesOriginAndResponse(t *testing.T) {
	server := miniredis.RunT(t)
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   int
	}{
		{"跨站", 200, strings.ReplaceAll(turnstileOK, "admin.example.org", "shop.example.org"), 403},
		{"动作不一致", 200, strings.ReplaceAll(turnstileOK, "admin_login", "register"), 403},
		{"无效", 200, `{"success":false,"error-codes":["invalid-input-response"]}`, 403},
		{"过期或重放", 200, `{"success":false,"error-codes":["timeout-or-duplicate"]}`, 403},
		{"无效凭据", 200, `{"success":false,"error-codes":["invalid-input-secret"]}`, 503},
		{"上游故障", 200, `{"success":false,"error-codes":["internal-error"]}`, 503},
		{"缺少结果", 200, `{}`, 503},
		{"冲突结果", 200, `{"success":false,"success":true,"hostname":"admin.example.org","action":"admin_login"}`, 503},
		{"无效响应", 200, turnstileOK + " trailing", 503},
		{"重定向", 307, turnstileOK, 503},
		{"限流", 429, turnstileOK, 503},
		{"过大", 200, turnstileOK + strings.Repeat(" ", 16<<10), 503},
		{"后端错误", 500, "test-secret", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			v := turnstileFixture(t, server, func(req *http.Request) (*http.Response, error) {
				calls++
				return turnstileReply(tc.status, tc.body), nil
			})
			err := v.Verify(t.Context(), "invalid-token", "")
			status, ok := facing.StatusOf(err)
			if !ok || status != tc.want || calls != 1 || len(server.Keys()) != 0 || strings.Contains(err.Error(), "test-secret") {
				t.Fatal("拒绝结果、请求次数或存储不符", status, err, calls)
			}
		})
	}
}

func TestTurnstileInputAndFailure(t *testing.T) {
	server := miniredis.RunT(t)
	calls := 0
	v := turnstileFixture(t, server, func(req *http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("test-secret transport error")
	})
	for _, token := range []string{"", " ", strings.Repeat("a", 2049)} {
		if err := v.Verify(t.Context(), token, ""); err != errHumanBad || calls != 0 {
			t.Fatal("非法令牌不应出站")
		}
	}
	if err := v.Verify(t.Context(), "token", ""); err != errHumanBusy || calls != 1 {
		t.Fatal("网络错误不应泄露或重试", err)
	}
	v.client = turnstileClient(turnstileTransport(func(req *http.Request) (*http.Response, error) {
		return turnstileReply(200, turnstileOK), nil
	}))
	server.Close()
	if err := v.Verify(t.Context(), "token", ""); err != errHumanBusy {
		t.Fatal("Redis 失效应拒绝", err)
	}
}

func TestTurnstileSharedReplayProtection(t *testing.T) {
	server := miniredis.RunT(t)
	verify := func(req *http.Request) (*http.Response, error) {
		if req.Method != "POST" || req.URL.String() != turnstileSiteverify || req.ParseForm() != nil || req.PostForm.Get("response") != "one-time-token" || req.PostForm.Get("secret") != "test-secret" || req.PostForm.Get("remoteip") != "192.0.2.2" {
			t.Error("发送到验证端的契约不符")
		}
		return turnstileReply(200, turnstileOK), nil
	}
	instances := []*Turnstile{turnstileFixture(t, server, verify), turnstileFixture(t, server, verify)}
	if instances[0].SiteKey() != "site" {
		t.Fatal("未提供公开站点键")
	}
	var wg sync.WaitGroup
	var accepted atomic.Int64
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	for i := range 12 {
		wg.Go(func() {
			err := instances[i%2].Verify(ctx, "one-time-token", "192.0.2.2")
			if err == nil {
				accepted.Add(1)
			} else if err != errHumanBad {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	keys := server.Keys()
	if accepted.Load() != 1 || len(keys) != 1 || strings.Contains(keys[0], "one-time-token") || server.TTL(keys[0]) != 5*time.Minute {
		t.Fatal("并发重放防护或过期时间不符", accepted.Load())
	}
	server.FastForward(5 * time.Minute)
	if len(server.Keys()) != 0 {
		t.Fatal("验证摘要未过期")
	}
}

func TestTurnstileRejectsPublicDemoKeys(t *testing.T) {
	for _, key := range []string{
		"1x00000000000000000000AA", "2x00000000000000000000AB", "1x00000000000000000000BB", "2x00000000000000000000BB", "3x00000000000000000000FF",
		"1x0000000000000000000000000000000AA", "2x0000000000000000000000000000000AA", "3x0000000000000000000000000000000AA",
	} {
		if _, err := NewTurnstile(key, "private", "admin.example.org", &redis.Client{}); err == nil || strings.Contains(err.Error(), key) {
			t.Fatal("未拒绝演示公钥或异常泄露凭据")
		}
		if _, err := NewVisitorChallenge("site", key, []string{"shop.example.org"}, true, true, &redis.Client{}); err == nil || strings.Contains(err.Error(), key) {
			t.Fatal("未拒绝演示密钥或异常泄露凭据")
		}
	}
}
