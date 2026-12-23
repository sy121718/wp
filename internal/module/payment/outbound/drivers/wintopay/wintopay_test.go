package wintopay

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"

	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/outbound"
	json "go_wp/pkg/jsonx"
)

func TestCardProtocolVector(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	priv := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(key))
	pub := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&key.PublicKey))
	payload := map[string]any{"status": "paid", "amount_value": "1000", "currency": "JPY", "id": "T1", "request_id": "R1", "metadata": map[string]any{"url": "https://example.com/例", "omit": "", "bool": false, "zero": 0}}
	encoded, err := phpCallbackEncoding(clean(payload))
	if err != nil {
		t.Fatal(err)
	}
	signature, err := sign(encoded, priv)
	if err != nil {
		t.Fatal(err)
	}
	payload["sign_verify"] = signature
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	out, err := (Driver{Card: true}).VerifyWebhook(t.Context(), outbound.ChannelRuntimeConfig{Public: map[string]any{"wtp_public_key": pub}}, &outbound.RawWebhookReq{Body: raw})
	if err != nil || out.AmountMinor != 1000 || out.EventType != "paid" {
		t.Fatalf("签名向量不匹配: %v %v", out, err)
	}
	if got := outbound.FormatDecimal(1000, "JPY"); got != "1000" {
		t.Fatalf("JPY 格式为 %s", got)
	}
	addr := outbound.InitiateReq{Shipping: paymentdto.Address{Country: "HK"}, Billing: paymentdto.Address{Country: "SG"}}
	if address(addr, false)["postal_code"] != "000000" || address(addr, true)["state"] == "" {
		t.Fatal("地址默认值未应用")
	}
}

func TestRedirectProtocolVector(t *testing.T) {
	cfg := outbound.ChannelRuntimeConfig{Public: map[string]any{"merchant_id": "M1"}, Secrets: map[string]string{"md5_key": "secret"}}
	digest := sha256.Sum256([]byte("T1paid1.23secretM1R1"))
	data := map[string]string{"id": "T1", "status": "paid", "amount_value": "1.23", "currency": "USD", "request_id": "R1", "sign_verify": hex.EncodeToString(digest[:])}
	raw, _ := json.Marshal(data)
	out, err := (Driver{}).VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Body: raw})
	if err != nil || out.AmountMinor != 123 || out.ProviderRequestID != "R1" {
		t.Fatalf("跳转向量不匹配: %v %v", out, err)
	}
	data["amount_value"] = "0.01"
	raw, _ = json.Marshal(data)
	if _, err := (Driver{}).VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Body: raw}); err == nil {
		t.Fatal("签名应拒绝金额变更")
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCardTokenAndPaymentWireSignatures(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privateKey := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(key))
	publicKey := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&key.PublicKey))
	cfg := outbound.ChannelRuntimeConfig{Mode: "sandbox", Public: map[string]any{"merchant_id": "M1", "site_domain": "shop.example.com", "wtp_public_key": publicKey}, Secrets: map[string]string{"private_key": privateKey, "api_key": "test-api-key"}}
	response := func(body string, header http.Header) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	d := Driver{Card: true, client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		stamp := r.Header.Get("X-Timestamp")
		if r.Header.Get("X-Merchant-Id") != "M1" || stamp == "" {
			t.Error("缺商户身份或时间戳")
		}
		switch r.URL.Path {
		case "/v3/merchants/token":
			if r.Method != "GET" || r.Header.Get("X-Api-Key") != "" || !verify([]byte("merchant_id=M1&site_domain=shop.example.com&timestamp="+stamp), publicKey, r.Header.Get("X-Signature")) {
				t.Error("卡令牌请求签名错误")
			}
			return response(`{"code":"0000","data":{"token":"TOK"}}`, nil)
		case "/v3/merchants/payments":
			body, err := io.ReadAll(r.Body)
			if err != nil || r.Method != "POST" || !verify(body, publicKey, r.Header.Get("X-Signature")) || !strings.Contains(string(body), `"amount":"1000"`) || !strings.Contains(string(body), "000000") || strings.Contains(string(body), `:""`) {
				t.Errorf("卡支付请求签名或事实错误: %s %v", body, err)
			}
			raw := []byte(`{"amount_value":"1000","currency":"JPY","id":"T1","request_id":"R1","status":"paid","timestamp":"fixed"}`)
			sig, err := sign(raw, privateKey)
			if err != nil {
				t.Fatal(err)
			}
			return response(`{"code":"0000","data":{"currency":"JPY","amount_value":"1000","id":"T1","request_id":"R1","status":"paid"}}`, http.Header{"X-Timestamp": []string{"fixed"}, "X-Signature": []string{sig}})
		default:
			t.Fatalf("意外的支付端点 %s", r.URL.Path)
			return nil, nil
		}
	})}}
	token, err := d.Iframe(t.Context(), cfg)
	if err != nil || token.ClientToken != "TOK" {
		t.Fatalf("支付令牌 %v %v", token, err)
	}
	result, err := d.Initiate(t.Context(), cfg, &outbound.InitiateReq{OrderNo: "ORD", AmountMinor: 1000, Currency: "JPY", PaymentToken: "CARD-TOKEN", Shipping: paymentdto.Address{Country: "HK"}})
	if err != nil || result.ProviderTradeNo != "T1" || result.AmountMinor != 1000 {
		t.Fatalf("支付发起 %v %v", result, err)
	}
}

func TestCardInitiateRejectsDeclinedOrUnknownStatusWithoutRedirect(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privateKey := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(key))
	publicKey := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&key.PublicKey))
	cfg := outbound.ChannelRuntimeConfig{Mode: "sandbox", Public: map[string]any{"merchant_id": "M1", "site_domain": "shop.example.com", "wtp_public_key": publicKey}, Secrets: map[string]string{"private_key": privateKey, "api_key": "test-api-key"}}
	for _, tc := range []struct {
		name string
		data string
		raw  string
	}{
		{"failed", `{"currency":"USD","amount_value":"10.00","id":"T1","request_id":"R1","status":"failed"}`, `{"amount_value":"10.00","currency":"USD","id":"T1","request_id":"R1","status":"failed","timestamp":"fixed"}`},
		{"declined", `{"currency":"USD","amount_value":"10.00","id":"T1","request_id":"R1","status":"declined"}`, `{"amount_value":"10.00","currency":"USD","id":"T1","request_id":"R1","status":"declined","timestamp":"fixed"}`},
		{"empty_status_no_redirect", `{"currency":"USD","amount_value":"10.00","id":"T1","request_id":"R1"}`, `{"amount_value":"10.00","currency":"USD","id":"T1","request_id":"R1","timestamp":"fixed"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sig, err := sign([]byte(tc.raw), privateKey)
			if err != nil {
				t.Fatal(err)
			}
			d := Driver{Card: true, client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: 200,
					Header:     http.Header{"X-Timestamp": []string{"fixed"}, "X-Signature": []string{sig}},
					Body:       io.NopCloser(strings.NewReader(`{"code":"0000","data":` + tc.data + `}`)),
				}, nil
			})}}
			if _, err := d.Initiate(t.Context(), cfg, &outbound.InitiateReq{OrderNo: "ORD", AmountMinor: 1000, Currency: "USD", PaymentToken: "TOK"}); err != outbound.ErrGateway {
				t.Fatalf("期望拒付/未知状态返回 ErrGateway，得到 %v", err)
			}
		})
	}
}
