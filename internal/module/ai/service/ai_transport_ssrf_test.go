package aiservice

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"
	"testing/synctest"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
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

func TestAIDialSharesRemainingBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), DialTimeout)
		defer cancel()
		time.Sleep(time.Second) // 解析占用一秒，后面两条地址只能分享剩余四秒。
		first := net.IPAddr{IP: net.ParseIP("93.184.216.34")}
		ips := []net.IPAddr{first, first, {IP: net.ParseIP("93.184.216.35")}}
		client, server := net.Pipe()
		defer server.Close()
		defer client.Close()
		count := 0
		conn, err := dialAIAddresses(ctx, "tcp", "443", ips, func(attempt context.Context, network, address string) (net.Conn, error) {
			count++
			deadline, ok := attempt.Deadline()
			if !ok || network != "tcp" {
				t.Fatal("缺失连接时限或协议错误")
			}
			if count == 1 {
				if address != "93.184.216.34:443" || deadline.Sub(start) != 3*time.Second {
					t.Fatalf("首地址没有给备用地址留出两秒 %s %v", address, deadline.Sub(start))
				}
				<-attempt.Done()
				return nil, attempt.Err()
			}
			if address != "93.184.216.35:443" || deadline.Sub(start) != DialTimeout || time.Until(deadline) != 2*time.Second {
				t.Fatalf("备用地址或剩余拨号预算错误 %s %v", address, time.Until(deadline))
			}
			return client, nil
		})
		if err != nil || conn != client || count != 2 {
			t.Fatalf("首地址超时后未切到备用地址 count=%d err=%v", count, err)
		}
	})
}

func TestAIDialChecksEveryAnswerBeforeConnecting(t *testing.T) {
	for _, bad := range []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}, {IP: net.ParseIP("198.18.1.77")}, {IP: net.ParseIP("93.184.216.35"), Zone: "eth0"}, {}} {
		ctx, cancel := context.WithTimeout(context.Background(), DialTimeout)
		_, err := dialAIAddresses(ctx, "tcp", "443", []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}, bad}, func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("解析结果中有禁用地址时不得拨号")
			return nil, nil
		})
		cancel()
		if !errors.Is(err, ErrURLDenied) {
			t.Fatalf("应拒绝整组地址 %v", err)
		}
	}
}

func TestAIDialStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), DialTimeout)
	defer cancel()
	calls := 0
	_, err := dialAIAddresses(ctx, "tcp", "443", []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}, {IP: net.ParseIP("93.184.216.35")}}, func(context.Context, string, string) (net.Conn, error) {
		calls++
		cancel()
		return nil, io.EOF
	})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("取消后仍尝试备用地址 %d %v", calls, err)
	}
}

func TestAITransportFailureCategories(t *testing.T) {
	for _, tc := range []struct {
		cause error
		want  string
	}{
		{ErrURLUnresolvable, "dns"}, {ErrURLDenied, "address_denied"}, {&net.DNSError{Name: "private.invalid", Err: "secret"}, "dns"},
		{&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("secret")}, "connection"},
		{&tls.CertificateVerificationError{Err: x509.HostnameError{Host: "hidden.invalid"}}, "certificate"},
		{tls.RecordHeaderError{Msg: "secret"}, "tls"},
		{context.DeadlineExceeded, "timeout"}, {context.Canceled, "cancelled"}, {errors.New("secret"), "transport"},
	} {
		err := &url.Error{Op: "Post", URL: "https://private.invalid?key=secret", Err: tc.cause}
		if got := chatTransportFailure(err); got != tc.want {
			t.Errorf("分类错误 %q，预期 %q", got, tc.want)
		}
	}
}

type failedChatTransport struct{ calls int }

func (tr *failedChatTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	tr.calls++
	defer r.Body.Close()
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return nil, err
	}
	return nil, &net.OpError{Op: "read", Net: "tcp", Err: io.ErrUnexpectedEOF}
}

func TestAITransportNoReplayAfterHTTPFailure(t *testing.T) {
	original := lookupIP
	t.Cleanup(func() { lookupIP = original })
	lookupIP = func(*net.Resolver, context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}, {IP: net.ParseIP("93.184.216.35")}}, nil
	}
	p := &aimodel.AIProviderEntity{ProviderKey: "test", BaseURL: "https://provider.invalid/v1", Protocol: aienums.ProtocolOpenAIChatCompletions}
	for _, stream := range []bool{false, true} {
		tr := &failedChatTransport{}
		client := &http.Client{Transport: tr}
		svc := Service{client: client, streamClient: client}
		_, err := svc.requestChat(context.Background(), p, protocolRequestInput{Stream: stream, Model: "test", Messages: []aidto.ChatMessage{{Role: "user", Content: "已提交请求"}}})
		if !errors.Is(err, ErrInternal) || tr.calls != 1 {
			t.Fatalf("HTTP 失败不得重放 stream=%t calls=%d err=%v", stream, tr.calls, err)
		}
	}
}
