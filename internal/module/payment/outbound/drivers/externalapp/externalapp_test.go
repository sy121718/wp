package externalapp

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/internal/module/payment/outbound"
	"go_wp/pkg/httpclient/ssrf"
)

func TestSignedInitiate(t *testing.T) {
	const secret = "fixed-external-test-secret"
	app := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if r.URL.Path != "/initiate" || r.Header.Get("X-GWP-Channel") != "ext_test" || r.Header.Get("X-GWP-Signature") != hex.EncodeToString(signed(secret, r.Header.Get("X-GWP-Timestamp"), raw)) {
			t.Error("外部发起请求的签名或地址错误")
		}
		_, _ = io.WriteString(w, `{"action_type":"redirect","redirect_url":"https://payment.example.com/checkout","provider_trade_no":"ext-ref"}`)
	}))
	defer app.Close()
	d := New()
	d.client = app.Client()
	action, err := d.Initiate(t.Context(), outbound.ChannelRuntimeConfig{Code: "ext_test", Public: map[string]any{"app_base_url": app.URL}, Secrets: map[string]string{"shared_secret": secret}}, &outbound.InitiateReq{OrderNo: "ORD-1", AmountMinor: 1234, Currency: "USD"})
	if err != nil || action.Action.Type != "redirect" || action.ProviderTradeNo != "ext-ref" {
		t.Fatalf("支付动作: %v %v", action, err)
	}
}

// TestTransportRejectsForbiddenIP 验证外部支付应用驱动的自定义 Transport 在拨号阶段拒绝受禁地址。
func TestTransportRejectsForbiddenIP(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:80", "10.0.0.1:443", "169.254.169.254:80", "[::1]:80"} {
		t.Run(addr, func(t *testing.T) {
			d := New()
			transport, ok := d.client.Transport.(*http.Transport)
			if !ok || transport.DialContext == nil {
				t.Fatalf("驱动未配置自定义 DialContext")
			}
			if _, err := transport.DialContext(context.Background(), "tcp", addr); !errors.Is(err, ssrf.ErrForbidden) {
				t.Fatalf("受禁地址 %s 期望返回 ssrf.ErrForbidden，得到 %v", addr, err)
			}
		})
	}
}
