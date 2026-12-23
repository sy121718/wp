package paypal

import (
	paymentdto "go_wp/internal/module/payment/dto"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go_wp/internal/module/payment/outbound"
)

func TestOrdersWebhookCaptureAndRefund(t *testing.T) {
	const approved = `{"id":"ORDER-1","status":"APPROVED","purchase_units":[{"custom_id":"TEST-1","amount":{"currency_code":"USD","value":"5.00"}}]}`
	const completed = `{"id":"ORDER-1","status":"COMPLETED","purchase_units":[{"custom_id":"TEST-1","payments":{"captures":[{"id":"CAP-1","status":"COMPLETED","amount":{"currency_code":"USD","value":"5.00"}}]}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/oauth2/token" && r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("未使用通道 OAuth 凭证")
		}
		var raw string
		switch r.URL.Path {
		case "/v1/oauth2/token":
			raw = `{"access_token":"test-token","expires_in":1200}`
		case "/v2/checkout/orders":
			body, _ := io.ReadAll(r.Body)
			if strings.Contains(string(body), "brand_name") {
				t.Errorf("未设置的品牌必须省略 %s", body)
			}
			if r.Header.Get("PayPal-Request-Id") != "stable-init" {
				t.Error("缺少发起幂等键")
			}
			raw = `{"id":"ORDER-1","links":[{"rel":"approve","href":"https://www.paypal.com/checkoutnow"}]}`
		case "/v1/notifications/verify-webhook-signature":
			raw = `{"verification_status":"SUCCESS"}`
		case "/v2/checkout/orders/ORDER-1":
			raw = approved
		case "/v2/checkout/orders/ORDER-1/capture":
			if r.Header.Get("PayPal-Request-Id") != "stable-capture" {
				t.Error("缺少捕获幂等键")
			}
			raw = completed
		case "/v2/payments/captures/CAP-1/refund", "/v2/payments/refunds/REFUND-1":
			raw = `{"id":"REFUND-1","status":"COMPLETED","amount":{"currency_code":"USD","value":"5.00"}}`
		default:
			t.Errorf("未预期 PayPal 地址 %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		_, _ = io.WriteString(w, raw)
	}))
	defer server.Close()
	d := New()
	d.client = server.Client()
	d.endpoint = func(string) string { return server.URL }
	cfg := outbound.ChannelRuntimeConfig{Mode: "sandbox", ProjectID: "project-1", ChannelID: "channel-1", Public: map[string]any{"client_id": "client-1", "webhook_id": "hook-1"}, Secrets: map[string]string{"client_secret": "sandbox-test"}}
	init, err := d.Initiate(t.Context(), cfg, &outbound.InitiateReq{OrderNo: "TEST-1", AmountMinor: 500, Currency: "USD", IdempotencyKey: "stable-init"})
	if err != nil || init.ProviderTradeNo != "ORDER-1" || init.Action.Type != "redirect" {
		t.Fatalf("发起: %v %v", init, err)
	}
	h := make(http.Header)
	for _, k := range []string{"PayPal-Transmission-Id", "PayPal-Cert-Url", "PayPal-Auth-Algo", "PayPal-Transmission-Sig"} {
		h.Set(k, "fixture")
	}
	h.Set("PayPal-Transmission-Time", time.Now().UTC().Format(time.RFC3339))
	event, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Header: h, Body: []byte(`{"event_type":"CHECKOUT.ORDER.APPROVED","resource":{"id":"ORDER-1"}}`)})
	if err != nil || event.EventType != outbound.EventApproved || event.AmountMinor != 500 {
		t.Fatalf("验签: %v %v", event, err)
	}
	event, err = d.Capture(t.Context(), cfg, event.ProviderTradeNo, "stable-capture")
	if err != nil || event.EventType != outbound.EventPaid || event.ProviderRequestID != "CAP-1" {
		t.Fatalf("捕获: %v %v", event, err)
	}
	refund, err := d.Refund(t.Context(), cfg, &outbound.RefundReq{RefundReq: paymentdto.RefundReq{AmountMinor: 500, Currency: "USD"}, ProviderTradeNo: event.ProviderTradeNo, ProviderRequestID: event.ProviderRequestID})
	if err != nil || refund.Status != "succeeded" || refund.ProviderRefundNo != "REFUND-1" {
		t.Fatalf("退款: %v %v", refund, err)
	}

	event, err = d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Header: h, Body: []byte(`{"event_type":"PAYMENT.CAPTURE.REFUNDED","resource":{"id":"REFUND-1"}}`)})
	if err != nil || !event.IsRefund || event.EventType != outbound.EventRefunded || event.AmountMinor != 500 || event.ProviderTradeNo != "REFUND-1" {
		t.Fatalf("退款回查 %+v %v", event, err)
	}
}
