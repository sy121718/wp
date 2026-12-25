package aiservice

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
)

// TestAITransportRejectsDNSRebinding 验证 AI 自定义 Transport 的拨号阶段会重新解析并校验 IP：
// 首次解析出公网地址通过 URL 校验后，DNS 变化为环回地址时必须在建立连接前拒绝。
func TestAITransportRejectsDNSRebinding(t *testing.T) {
	original := lookupIP
	t.Cleanup(func() { lookupIP = original })
	calls := 0
	lookupIP = func(_ *net.Resolver, _ context.Context, _ string) ([]net.IPAddr, error) {
		calls++
		ip := "93.184.216.34"
		if calls > 1 {
			ip = "127.0.0.1"
		}
		return []net.IPAddr{{IP: net.ParseIP(ip)}}, nil
	}
	if err := validateAIURL(context.Background(), "https://rebind.invalid/v1"); err != nil {
		t.Fatal(err)
	}
	client := newAIClient(ClientTimeout)
	defer client.CloseIdleConnections()
	_, err := client.Transport.(*http.Transport).DialContext(context.Background(), "tcp", "rebind.invalid:443")
	if !errors.Is(err, ErrURLDenied) {
		t.Fatalf("DNS 变化后必须在连接前拒绝，得到 %v（解析次数 %d）", err, calls)
	}
}

func TestValidateAIURLRejectsZoneAndPlainHTTP(t *testing.T) {
	original := lookupIP
	t.Cleanup(func() { lookupIP = original })

	// 公网地址禁止明文 HTTP（BUG-437）。
	if err := validateAIURL(context.Background(), "http://public.example.com/v1"); !errors.Is(err, ErrURLSchemeUnsupported) {
		t.Fatalf("公网明文 HTTP 应被拒，实际 %v", err)
	}
	// loopback 的 HTTP 保留给 SSRF 校验返回 ErrURLDenied。
	lookupIP = func(_ *net.Resolver, _ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	}
	if err := validateAIURL(context.Background(), "http://127.0.0.1:9/v1"); !errors.Is(err, ErrURLDenied) {
		t.Fatalf("回环 HTTP 应由 SSRF 拒绝 ErrURLDenied，实际 %v", err)
	}
	// 带 IPv6 Zone 的地址必须在预检阶段拒绝（BUG-490）。
	lookupIP = func(_ *net.Resolver, _ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34"), Zone: "eth0"}}, nil
	}
	if err := validateAIURL(context.Background(), "https://zone.example.com/v1"); !errors.Is(err, ErrURLDenied) {
		t.Fatalf("带 Zone 的解析结果应在预检拒绝 ErrURLDenied，实际 %v", err)
	}
}
