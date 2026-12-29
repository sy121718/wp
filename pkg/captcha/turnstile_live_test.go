//go:build turnstilelive

package captcha

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"go_wp/pkg/httpclient/ssrf"
	json "go_wp/pkg/jsonx"
)

// TestTurnstileLive 仅使用官方公开测试凭据和约定的模拟令牌。
// https://developers.cloudflare.com/turnstile/troubleshooting/testing/
// go test -tags turnstilelive ./pkg/captcha -run '^TestTurnstileLive$' -count=1 -v
func TestTurnstileLive(t *testing.T) {
	t.Run("Chrome", func(t *testing.T) {
		page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, "testdata/turnstile_live.html")
		}))
		defer page.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "python3", "testdata/turnstile_live.py", page.URL).CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Fatal("独立测试页未获得官方模拟回执", err)
		}
	})

	// 验证脚本已断言三个动作的回执都是该固定值。此处不接收外部传入的密钥或令牌。
	// 某些开发环境会把公网域名解析到代理模拟地址。仅本测试允许传入独立
	// 核对的官方当前公网解析，不改系统配置，仍执行 SSRF 两次检查及 TLS 域名认证。
	if raw := os.Getenv("GOWP_TURNSTILE_TEST_IP"); raw != "" {
		ip := net.ParseIP(raw)
		if ip == nil || ssrf.IsForbiddenIP(ip) {
			t.Fatal("联调只接受核实过的公网 IP")
		}
		original := ssrf.LookupIP
		t.Cleanup(func() { ssrf.LookupIP = original })
		ssrf.LookupIP = func(r *net.Resolver, ctx context.Context, host string) ([]net.IPAddr, error) {
			if host == "challenges.cloudflare.com" {
				return []net.IPAddr{{IP: ip}}, nil
			}
			return original(r, ctx, host)
		}
		t.Log("本次使用单独核验的公网解析，未验证系统 DNS")
	}
	client := turnstileClient(nil)
	for _, tc := range []struct{ name, secret, code string }{
		{"成功", "1x0000000000000000000000000000000AA", ""},
		{"无效", "2x0000000000000000000000000000000AA", "invalid-input-response"},
		{"已消费", "3x0000000000000000000000000000000AA", "timeout-or-duplicate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := url.Values{"secret": {tc.secret}, "response": {"XXXX.DUMMY.TOKEN.XXXX"}}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, turnstileSiteverify, strings.NewReader(values.Encode()))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			resp, err := client.Do(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			body, readErr := io.ReadAll(resp.Body)
			closeErr := resp.Body.Close()
			var result turnstileResponse
			if resp.StatusCode != 200 || readErr != nil || closeErr != nil || !json.Valid(body) || json.Unmarshal(body, &result) != nil || result.Success == nil {
				t.Fatal("Siteverify 返回异常", resp.StatusCode, readErr, closeErr)
			}
			if tc.code == "" {
				if !*result.Success || len(result.Codes) != 0 || result.Hostname != "example.com" || result.Action != "" {
					t.Fatal("测试成功响应与官方约定不一致")
				}
			} else if *result.Success || !slices.Equal(result.Codes, []string{tc.code}) {
				t.Fatal("供应商错误分类不符")
			}
			if err := result.check("example.com", "admin_login"); err != errHumanBad {
				t.Fatal("测试响应不能通过正式校验", err)
			}
			t.Logf("Siteverify HTTP %d, success=%t, hostname=%q, action=%q, codes=%v", resp.StatusCode, *result.Success, result.Hostname, result.Action, result.Codes)
		})
	}
}
