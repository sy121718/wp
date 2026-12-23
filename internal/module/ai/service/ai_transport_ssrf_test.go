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
	if err := validateAIURL("http://rebind.invalid/v1"); err != nil {
		t.Fatal(err)
	}
	client := newAIClient(ClientTimeout)
	defer client.CloseIdleConnections()
	_, err := client.Transport.(*http.Transport).DialContext(context.Background(), "tcp", "rebind.invalid:80")
	if !errors.Is(err, ErrURLDenied) {
		t.Fatalf("DNS 变化后必须在连接前拒绝，得到 %v（解析次数 %d）", err, calls)
	}
}
