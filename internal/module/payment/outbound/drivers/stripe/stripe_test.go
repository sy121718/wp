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
