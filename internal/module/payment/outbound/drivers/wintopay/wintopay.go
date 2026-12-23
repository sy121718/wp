package wintopay

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go_wp/internal/module/payment/outbound"
	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
)

const (
	liveKey    = "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA7DmZCWwj4oenifzli0jN9JE5LO0hg3FC4qk1kjYQSpBqKlPoDikYP/tkYVwIQZgACLlE6D5gdm7wpaVL1/t1xHuQX8BoEL2VcC6EY3n2W5aLHwAuzlQ5zts+hI11PUvzAJEyToolGLfTlBcjMsdR2i5gImz6PEQ/F2JSkC2qpTzxjExcJPGo49/LzgOB/rD0PtcG/KOBt79KzR8mjW1paX3sHYI+12gRr+POGOqAAzuMJiNTi5ZyF6ss3IJGiXt2tYzVVgyoa61D+2j3gXzJk4jhuSU11ibrUBoMxOmI/6E+YJ5cxFEBFnw4EhwsJ1+l63M4My3qJlh2TM2xoKmJewIDAQAB"
	sandboxKey = "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAt1z3Af3jVQIeTnsDi4oONEP+ZsaDbkCqNtUNcyESGRg9goOev1ErxEXPK20VjqrFUoFzN1Kt27Osh6E9B7LuZmvJpsIh7NnnFJ2OBufbgZpTleZmmf7uwbBti0x7oJMVSxvUqRJwFbj008WD2+EvPu0F9ASt4VV+yvsplJZiMDOynDCsw8/YXUoD2Ir0X2qfyqrDqfDu1YPmdzeXGOhjI/CKKtjLOrskqtDgYR08xX6sf3mBP20VjGKs/uklRYCB+jbftaWqQpJpdt/WXrmYxnJl2sHErSZOXtAM9jyTBOx/mmZFlEZ8pZPdsSO3rnH8s8IbGw4TTOPBnqghQ+t9iQIDAQAB"
)

// Driver 支持 Wintopay 托管卡组件和跳转支付。
type Driver struct {
	Card   bool
	client *http.Client
}

var (
	defaultWintopayClientOnce sync.Once
	defaultWintopayClient     *http.Client
)

func sharedWintopayClient() *http.Client {
	defaultWintopayClientOnce.Do(func() {
		defaultWintopayClient = &http.Client{
			Timeout:   15 * time.Second,
			Transport: httpclient.NewSafeTransport(false, 15*time.Second),
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	})
	return defaultWintopayClient
}

// New 构造带共享连接池安全客户端的 Wintopay 驱动。
func New(card bool) Driver {
	return Driver{Card: card, client: sharedWintopayClient()}
}

func (d Driver) Driver() string {
	if d.Card {
		return "wintopay_card"
	}
	return "wintopay_redirect"
}
func (d Driver) Spec() outbound.DriverSpec {
	spec := outbound.DriverSpec{Driver: d.Driver(), Title: "Wintopay", LabelKey: "wtpredir", ActionMode: "redirect", Fields: []outbound.ConfigField{
		{Key: "merchant_id", LabelKey: "merchantid", Kind: "text", Required: true}, {Key: "api_key", LabelKey: "apikey", Kind: "secret", Secret: true, Required: true},
	}}
	if d.Card {
		spec.LabelKey, spec.ActionMode = "wtpcard", "iframe_sdk"
		spec.Fields = append(spec.Fields, outbound.ConfigField{Key: "private_key", LabelKey: "privkey", Kind: "secret", Secret: true, Required: true}, outbound.ConfigField{Key: "wtp_public_key", LabelKey: "wtppubkey", Kind: "textarea"}, outbound.ConfigField{Key: "site_domain", LabelKey: "sitedomain", Kind: "text", Required: true}, outbound.ConfigField{Key: "accepted_cards", LabelKey: "cardlist", Kind: "text"})
	} else {
		spec.Fields = append(spec.Fields, outbound.ConfigField{Key: "md5_key", LabelKey: "md5key", Kind: "secret", Secret: true, Required: true}, outbound.ConfigField{Key: "local_gateways", LabelKey: "localgws", Kind: "text"})
	}
	return spec
}
func val(m map[string]any, k string) string {
	switch v := m[k].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}
func der(raw string) ([]byte, error) {
	if block, _ := pem.Decode([]byte(raw)); block != nil {
		return block.Bytes, nil
	}
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(raw), ""))
}
func private(raw string) (*rsa.PrivateKey, error) {
	b, err := der(raw)
	if err != nil {
		return nil, err
	}
	if key, err := x509.ParsePKCS1PrivateKey(b); err == nil {
		return key, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(b)
	if err != nil {
		return nil, err
	}
	key, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, outbound.ErrInvalidConfig
	}
	return key, nil
}
func public(raw string) (*rsa.PublicKey, error) {
	b, err := der(raw)
	if err != nil {
		return nil, err
	}
	if key, err := x509.ParsePKCS1PublicKey(b); err == nil {
		return key, nil
	}
	k, err := x509.ParsePKIXPublicKey(b)
	if err != nil {
		return nil, err
	}
	key, ok := k.(*rsa.PublicKey)
	if !ok {
		return nil, outbound.ErrInvalidConfig
	}
	return key, nil
}
func sign(raw []byte, key string) (string, error) {
	pk, err := private(key)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(raw)
	signature, err := rsa.SignPKCS1v15(rand.Reader, pk, crypto.SHA256, hash[:])
	return base64.StdEncoding.EncodeToString(signature), err
}
func verify(raw []byte, key, signature string) bool {
	pk, err := public(key)
	if err != nil {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	hash := sha256.Sum256(raw)
	return rsa.VerifyPKCS1v15(pk, crypto.SHA256, hash[:], sig) == nil
}
func (d Driver) ValidateConfig(pub map[string]any, sec map[string]string) error {
	if val(pub, "merchant_id") == "" || sec["api_key"] == "" {
		return outbound.ErrInvalidConfig
	}
	if d.Card {
		if val(pub, "site_domain") == "" {
			return outbound.ErrInvalidConfig
		}
		_, err := private(sec["private_key"])
		return err
	}
	if sec["md5_key"] == "" {
		return outbound.ErrInvalidConfig
	}
	return nil
}
func publicKey(cfg outbound.ChannelRuntimeConfig) string {
	if key := val(cfg.Public, "wtp_public_key"); key != "" {
		return key
	}
	if cfg.Mode == "live" {
		return liveKey
	}
	return sandboxKey
}
func endpoint(mode string) string {
	if mode == "live" {
		return "https://api.cartadicreditopay.com"
	}
	return "https://stg-gateway.wintopay.com"
}
func script(mode string) string {
	if mode == "live" {
		return "https://widget.cartadicreditopay.com/iframe.js"
	}
	return "https://stg-gateway.wintopay.com/icashier/iframe.js"
}
func clean(in any) any {
	switch v := in.(type) {
	case map[string]any:
		dst := make(map[string]any, len(v))
		for k, n := range v {
			if n != nil && n != "" {
				dst[k] = clean(n)
			}
		}
		return dst
	case []any:
		dst := make([]any, 0, len(v))
		for _, n := range v {
			if n != nil && n != "" {
				dst = append(dst, clean(n))
			}
		}
		return dst
	default:
		return v
	}
}
func (d Driver) request(ctx context.Context, cfg outbound.ChannelRuntimeConfig, method, path string, payload map[string]any) (map[string]any, http.Header, error) {
	raw, err := json.MarshalSign(clean(payload))
	if method == http.MethodGet {
		raw = nil
	}
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint(cfg.Mode)+path, bytes.NewReader(raw))
	if err != nil {
		return nil, nil, err
	}
	merchant, domain := val(cfg.Public, "merchant_id"), val(cfg.Public, "site_domain")
	req.Header.Set("X-MERCHANT-ID", merchant)
	req.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet {
		req.Header.Set("X-API-KEY", cfg.Secrets["api_key"])
	}
	if d.Card {
		stamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
		req.Header.Set("X-TIMESTAMP", stamp)
		req.Header.Set("X-SITE-DOMAIN", domain)
		input := raw
		if method == http.MethodGet {
			input = []byte("merchant_id=" + merchant + "&site_domain=" + domain + "&timestamp=" + stamp)
		}
		signature, err := sign(input, cfg.Secrets["private_key"])
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("X-SIGNATURE", signature)
	}
	client := d.client
	if client == nil {
		client = sharedWintopayClient()
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, nil, outbound.ErrGateway
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, nil, err
	}
	var out struct {
		Code string
		Data map[string]any
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Code != "0000" || out.Data == nil {
		return nil, nil, outbound.ErrGateway
	}
	return out.Data, res.Header, nil
}

// Iframe 根据卡组件通道的商户身份取得一次性令牌。
func (d Driver) Iframe(ctx context.Context, cfg outbound.ChannelRuntimeConfig) (*outbound.PaymentAction, error) {
	if !d.Card {
		return nil, outbound.ErrUnsupported
	}
	data, _, err := d.request(ctx, cfg, http.MethodGet, "/v3/merchants/token", nil)
	if err != nil {
		return nil, err
	}
	shield := "https://stg-gateway.wintopay.com/js/shield/v3"
	if cfg.Mode == "live" {
		shield = "https://js.cartadicreditopay.com/js/shield/v3"
	}
	return &outbound.PaymentAction{Type: "iframe_sdk", ScriptURL: script(cfg.Mode), ClientToken: val(data, "token"), SDKParams: map[string]string{"shield_script_url": shield}}, nil
}
func (d Driver) TestConnection(ctx context.Context, cfg outbound.ChannelRuntimeConfig) error {
	if !d.Card {
		return d.ValidateConfig(cfg.Public, cfg.Secrets)
	}
	_, err := d.Iframe(ctx, cfg)
	return err
}
func contains(list, value string) bool { return strings.Contains(","+list+",", ","+value+",") }
func address(in outbound.InitiateReq, billing bool) map[string]any {
	a := in.Shipping
	if billing {
		a = in.Billing
	}
	country := strings.ToUpper(a.Country)
	if a.State == "" && contains("AF,AX,AT,BH,BB,BE,BZ,BA,BG,BI,HR,CW,CZ,DK,EE,ET,FI,FR,GF,DE,GR,GP,GG,HU,IS,IR,IM,IL,KW,LV,LB,LI,LU,MT,MQ,YT,NL,NZ,NO,PL,PT,PR,RE,RW,MF,RS,SG,SK,SI,KR,LK,SE,CH,AE,GB,VN", country) {
		a.State = a.City
		if a.State == "" {
			a.State = "default"
		}
	}
	if a.PostalCode == "" && contains("BH,BD,CL,CO,GH,HK,IE,JM,NP,UG,VN,ZW,BO,MZ,NL,NG,NO,WS,ST,AO,BS,BZ,CW,GT,KN,AE", country) {
		a.PostalCode = "000000"
	}
	if country == "SG" && a.City == "" {
		a.City = a.State
		if a.City == "" {
			a.City = "default"
		}
	}
	first, last := a.FirstName, a.LastName
	if first == "" {
		first, last, _ = strings.Cut(a.Name, " ")
		if last == "" {
			last = first
		}
	}
	return map[string]any{"first_name": first, "last_name": last, "email": in.Customer.Email, "phone": a.Phone, "address_line1": a.Address, "address_line2": a.Address2, "city": a.City, "state": a.State, "postal_code": a.PostalCode, "country": country}
}
func (d Driver) Initiate(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	path := "/v3/payments"
	payload := map[string]any{"amount": outbound.FormatDecimal(in.AmountMinor, in.Currency), "currency": in.Currency, "merchant_reference": in.OrderNo, "products": in.Items, "billing_details": address(*in, true), "shipping_details": address(*in, false), "ip": in.IPAddress, "user_agent": in.UserAgent, "return_url": in.NotifyURL, "redirect_url": in.ReturnURL}
	if d.Card {
		if in.PaymentToken == "" {
			return nil, outbound.ErrInvalidConfig
		}
		path = "/v3/merchants/payments"
		payload["model"] = "EMBED"
		payload["payment_information"] = map[string]any{"card_token": in.PaymentToken, "sid": in.SessionID, "payment_method": "card"}
	} else if methods := val(cfg.Public, "local_gateways"); methods != "" {
		payload["payment_method"] = methods
	}
	data, h, err := d.request(ctx, cfg, http.MethodPost, path, payload)
	if err != nil {
		return nil, err
	}
	if d.Card {
		data["timestamp"] = h.Get("X-TIMESTAMP")
		raw, err := phpJSONEncoding(clean(data), false)
		if err != nil || !verify(raw, publicKey(cfg), h.Get("X-SIGNATURE")) {
			return nil, outbound.ErrSignature
		}
	}
	currency := val(data, "currency")
	minor, err := outbound.ParseToMinor(val(data, "amount_value"), currency)
	if err != nil || !strings.EqualFold(currency, in.Currency) || minor != in.AmountMinor {
		return nil, outbound.ErrGateway
	}
	status := strings.ToLower(strings.TrimSpace(val(data, "status")))
	target := val(data, "redirect_url")
	action := outbound.PaymentAction{Type: "redirect", RedirectURL: target}
	if d.Card {
		switch status {
		case "failed", "declined", "decline", "cancelled", "canceled", "rejected", "error", "voided", "expired":
			return nil, outbound.ErrGateway
		}
		if target == "" {
			// 无 3DS 跳转时仅允许明确的受理/成功态，拒付或缺失状态不得视为发起成功。
			switch status {
			case "paid", "succeeded", "processing", "pending", "authorized":
				action.Type = "none"
			default:
				return nil, outbound.ErrGateway
			}
		}
	}
	if val(data, "id") == "" || outbound.ValidateAction(d.Driver(), action) != nil {
		return nil, outbound.ErrGateway
	}
	return &outbound.InitiateResp{Action: action, ProviderTradeNo: val(data, "id"), ProviderRequestID: val(data, "request_id"), Currency: currency, AmountMinor: minor}, nil
}
func (d Driver) VerifyWebhook(_ context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
	var data map[string]any
	if in.Direction == "return" {
		data = make(map[string]any, len(in.Query))
		for k, values := range in.Query {
			if k == "ref" {
				continue
			}
			if len(values) != 1 {
				return nil, outbound.ErrSignature
			}
			data[k] = values[0]
		}
	} else if err := json.Unmarshal(in.Body, &data); err != nil {
		return nil, outbound.ErrSignature
	}
	signature := val(data, "sign_verify")
	delete(data, "sign_verify")
	if d.Card {
		raw, err := phpCallbackEncoding(clean(data))
		if in.Direction == "return" {
			raw, err = phpJSONEncoding(clean(data), false)
		}
		if err != nil || !verify(raw, publicKey(cfg), signature) {
			return nil, outbound.ErrSignature
		}
	} else {
		key := cfg.Secrets["md5_key"]
		merchant := val(cfg.Public, "merchant_id")
		if key == "" || merchant == "" {
			return nil, outbound.ErrSignature
		}
		hash := sha256.Sum256([]byte(val(data, "id") + val(data, "status") + val(data, "amount_value") + key + merchant + val(data, "request_id")))
		sig, err := hex.DecodeString(signature)
		if err != nil || !hmac.Equal(hash[:], sig) {
			return nil, outbound.ErrSignature
		}
	}
	currency := val(data, "currency")
	minor, err := outbound.ParseToMinor(val(data, "amount_value"), currency)
	if err != nil {
		return nil, err
	}
	kind := outbound.EventPending
	switch val(data, "status") {
	case "paid":
		kind = outbound.EventPaid
	case "failed":
		kind = outbound.EventFailed
	case "cancelled", "canceled":
		kind = outbound.EventCancelled
	}
	return &outbound.WebhookEvent{EventType: kind, ProviderTradeNo: val(data, "id"), ProviderRequestID: val(data, "request_id"), Currency: currency, AmountMinor: minor, AckBody: "[success]"}, nil
}
func (Driver) Query(context.Context, outbound.ChannelRuntimeConfig, *outbound.QueryReq) (*outbound.QueryResp, error) {
	return nil, outbound.ErrUnsupported
}
func (Driver) Refund(context.Context, outbound.ChannelRuntimeConfig, *outbound.RefundReq) (*outbound.RefundResp, error) {
	return nil, outbound.ErrUnsupported
}
func (Driver) SupportsRefund() bool { return false }

func phpCallbackEncoding(v any) ([]byte, error) { return phpJSONEncoding(v, true) }

func phpJSONEncoding(v any, escapeSlash bool) ([]byte, error) {
	data, err := json.MarshalSign(v)
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	for _, r := range string(data) {
		if r == '/' && escapeSlash {
			out.WriteString("\\/")
			continue
		}
		if r < 128 {
			out.WriteRune(r)
			continue
		}
		if r > 0xffff {
			high := 0xd800 + ((r - 0x10000) >> 10)
			low := 0xdc00 + ((r - 0x10000) & 0x3ff)
			out.WriteString("\\u" + strconv.FormatInt(int64(high), 16) + "\\u" + strconv.FormatInt(int64(low), 16))
			continue
		}
		hex := strconv.FormatInt(int64(r), 16)
		out.WriteString("\\u" + strings.Repeat("0", 4-len(hex)) + hex)
	}
	return []byte(out.String()), nil
}
