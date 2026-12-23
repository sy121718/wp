package stripe

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	stripeapi "github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/webhook"
	"go_wp/internal/module/payment/outbound"
)

func TestIsolatedClientsAndSignedWebhook(t *testing.T) {
	creds := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		creds <- r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"cs_123","url":"https://checkout.stripe.com/session","amount_total":500,"currency":"usd"}`)
	}))
	defer server.Close()
	d := Driver{backends: stripeapi.NewBackendsWithConfig(&stripeapi.BackendConfig{URL: stripeapi.String(server.URL), HTTPClient: server.Client()})}
	for _, key := range []string{"sk_test_project_a", "sk_test_project_b"} {
		cfg := outbound.ChannelRuntimeConfig{Mode: "sandbox", Secrets: map[string]string{"secret_key": key, "webhook_secret": "whsec_test"}}
		if _, err := d.Initiate(t.Context(), cfg, &outbound.InitiateReq{OrderNo: "ORD", AmountMinor: 500, Currency: "USD"}); err != nil {
			t.Fatal(err)
		}
		if got := <-creds; got != "Bearer "+key {
			t.Fatalf("通道密钥未独立使用: %q", got)
		}
		body := []byte(`{"id":"evt_1","type":"checkout.session.completed","api_version":"` + stripeapi.APIVersion + `","data":{"object":{"id":"cs_123","payment_status":"paid","mode":"payment","amount_total":500,"currency":"usd"}}}`)
		proof := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: body, Secret: "whsec_test", Timestamp: time.Now()})
		header := make(http.Header)
		header.Set("Stripe-Signature", proof.Header)
		out, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Body: body, Header: header})
		if err != nil || out.EventType != "paid" || out.AmountMinor != 500 {
			t.Fatalf("验签结果 %v: %v", out, err)
		}
		header.Set("Stripe-Signature", "invalid")
		if _, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Body: body, Header: header}); err == nil {
			t.Fatal("拒绝无效 Stripe 签名")
		}
	}
}

func TestSignedRefundStatus(t *testing.T) {
	d := Driver{}
	cfg := outbound.ChannelRuntimeConfig{Mode: "sandbox", Secrets: map[string]string{"webhook_secret": "whsec_test"}}
	for status, want := range map[string]string{"succeeded": outbound.EventRefunded, "canceled": outbound.EventFailed, "failed": outbound.EventFailed, "pending": outbound.EventPending} {
		body := []byte(`{"id":"evt_ref","type":"refund.updated","api_version":"` + stripeapi.APIVersion + `","data":{"object":{"id":"re_123","status":"` + status + `","payment_intent":"pi_1","amount":500,"currency":"usd","metadata":{"refund_no":"order-1","refund_id":"id-1"}}}}`)
		proof := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: body, Secret: "whsec_test", Timestamp: time.Now()})
		header := make(http.Header)
		header.Set("Stripe-Signature", proof.Header)
		e, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Body: body, Header: header})
		if err != nil || !e.IsRefund || e.EventType != want || e.RefundNo != "order-1" || e.RefundID != "id-1" || e.ProviderRequestID != "pi_1" || e.AmountMinor != 500 || e.ProviderTradeNo != "re_123" {
			t.Fatalf("退款状态 %s %+v %v", status, e, err)
		}
		body[0] = 'x'
		if _, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Body: body, Header: header}); err == nil {
			t.Fatal("篡改退款回执应拒绝")
		}
	}
}

func TestVerifyWebhookIgnoresAPIVersionMismatch(t *testing.T) {
	d := Driver{}
	cfg := outbound.ChannelRuntimeConfig{Mode: "sandbox", Secrets: map[string]string{"webhook_secret": "whsec_test"}}
	body := []byte(`{"id":"evt_old_ver","type":"checkout.session.completed","api_version":"2020-08-27","data":{"object":{"id":"cs_old","payment_status":"paid","mode":"payment","amount_total":1234,"currency":"usd"}}}`)
	proof := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: body, Secret: "whsec_test", Timestamp: time.Now()})
	header := make(http.Header)
	header.Set("Stripe-Signature", proof.Header)
	out, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Body: body, Header: header})
	if err != nil || out == nil || out.EventType != outbound.EventPaid || out.ProviderTradeNo != "cs_old" || out.AmountMinor != 1234 {
		t.Fatalf("期望忽略 API 版本差异并验签成功，得到 %+v %v", out, err)
	}
}
