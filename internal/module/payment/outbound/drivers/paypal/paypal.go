package paypal

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"go_wp/internal/module/payment/outbound"
	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
)

// Driver 封装 PayPal Orders v2 接口并按通道缓存 OAuth 凭证。
type Driver struct {
	client   *http.Client
	endpoint func(string) string
	tokens   sync.Map
}

type oauthToken struct {
	token            string
	expires          time.Time
	id, secret, mode string
}

// New 创建 PayPal 通道驱动。
func New() *Driver {
	return &Driver{
		client: &http.Client{
			Timeout:   12 * time.Second,
			Transport: httpclient.NewSafeTransport(false, 12*time.Second),
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		endpoint: func(mode string) string {
			if mode == "live" {
				return "https://api-m.paypal.com"
			}
			return "https://api-m.sandbox.paypal.com"
		},
	}
}
func (*Driver) Driver() string { return "paypal" }
func (*Driver) Spec() outbound.DriverSpec {
	return outbound.DriverSpec{Driver: "paypal", LabelKey: "paypal", Title: "PayPal", ActionMode: "redirect", Fields: []outbound.ConfigField{
		{Key: "client_id", LabelKey: "clientid", Kind: "text", Required: true}, {Key: "client_secret", LabelKey: "clientsecret", Kind: "secret", Secret: true, Required: true},
		{Key: "webhook_id", LabelKey: "webhookid", Kind: "text", Required: true}, {Key: "brand_name", LabelKey: "brandname", Kind: "text"},
	}}
}
func text(cfg outbound.ChannelRuntimeConfig, key string) string {
	v, _ := cfg.Public[key].(string)
	return v
}
func (*Driver) ValidateConfig(pub map[string]any, sec map[string]string) error {
	id, _ := pub["client_id"].(string)
	hook, _ := pub["webhook_id"].(string)
	if id == "" || hook == "" || sec["client_secret"] == "" {
		return outbound.ErrInvalidConfig
	}
	return nil
}
func (d *Driver) token(ctx context.Context, cfg outbound.ChannelRuntimeConfig) (string, error) {
	id, secret := text(cfg, "client_id"), cfg.Secrets["client_secret"]
	key := cfg.ProjectID + ":" + cfg.ChannelID
	if value, ok := d.tokens.Load(key); ok {
		t := value.(oauthToken)
		if t.id == id && t.secret == secret && t.mode == cfg.Mode && time.Now().Before(t.expires) {
			return t.token, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint(cfg.Mode)+"/v1/oauth2/token", strings.NewReader("grant_type=client_credentials"))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(id, secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err = d.receive(req, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", outbound.ErrGateway
	}
	d.tokens.Store(key, oauthToken{token: out.AccessToken, expires: time.Now().Add(time.Duration(out.ExpiresIn-60) * time.Second), id: id, secret: secret, mode: cfg.Mode})
	return out.AccessToken, nil
}
func (d *Driver) TestConnection(ctx context.Context, cfg outbound.ChannelRuntimeConfig) error {
	_, err := d.token(ctx, cfg)
	return err
}
func (d *Driver) receive(req *http.Request, out any) error {
	res, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return outbound.ErrGateway
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}
func (d *Driver) call(ctx context.Context, cfg outbound.ChannelRuntimeConfig, method, path, key string, body, out any) error {
	token, err := d.token(ctx, cfg)
	if err != nil {
		return err
	}
	var reader io.Reader
	if raw, ok := body.([]byte); ok {
		reader = bytes.NewReader(raw)
	} else if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, d.endpoint(cfg.Mode)+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Prefer", "return=representation")
	if key != "" {
		req.Header.Set("PayPal-Request-Id", key)
	}
	return d.receive(req, out)
}

type amount struct {
	Currency string `json:"currency_code"`
	Value    string `json:"value"`
}
type capture struct {
	ID     string
	Status string
	Amount amount
}
type purchase struct {
	CustomID string `json:"custom_id"`
	Amount   amount
	Payments struct{ Captures []capture }
}
type order struct {
	ID, Status string
	Units      []purchase `json:"purchase_units"`
	Links      []struct{ Href, Rel string }
}

func (d *Driver) Initiate(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	experience := map[string]string{"return_url": in.ReturnURL, "cancel_url": in.CancelURL, "user_action": "PAY_NOW"}
	if brand := strings.TrimSpace(text(cfg, "brand_name")); brand != "" {
		experience["brand_name"] = brand
	}
	body := map[string]any{"intent": "CAPTURE", "purchase_units": []any{map[string]any{"custom_id": in.OrderNo, "amount": amount{Currency: in.Currency, Value: outbound.FormatDecimal(in.AmountMinor, in.Currency)}}}, "payment_source": map[string]any{"paypal": map[string]any{"experience_context": experience}}}
	var result order
	if err := d.call(ctx, cfg, http.MethodPost, "/v2/checkout/orders", in.IdempotencyKey, body, &result); err != nil {
		return nil, err
	}
	for _, link := range result.Links {
		if (link.Rel == "approve" || link.Rel == "payer-action") && result.ID != "" {
			return &outbound.InitiateResp{Action: outbound.PaymentAction{Type: "redirect", RedirectURL: link.Href}, ProviderTradeNo: result.ID, Currency: in.Currency, AmountMinor: in.AmountMinor}, nil
		}
	}
	return nil, outbound.ErrGateway
}
func fromOrder(result order) (*outbound.WebhookEvent, error) {
	if len(result.Units) != 1 || result.ID == "" {
		return nil, outbound.ErrGateway
	}
	unit := result.Units[0]
	reported := unit.Amount
	status := outbound.EventPending
	if result.Status == "APPROVED" {
		status = outbound.EventApproved
	}
	reference := ""
	if result.Status == "COMPLETED" {
		if len(unit.Payments.Captures) != 1 || unit.Payments.Captures[0].Status != "COMPLETED" {
			return nil, outbound.ErrGateway
		}
		c := unit.Payments.Captures[0]
		reported, status, reference = c.Amount, outbound.EventPaid, c.ID
	}
	minor, err := outbound.ParseToMinor(reported.Value, reported.Currency)
	if err != nil {
		return nil, err
	}
	return &outbound.WebhookEvent{EventType: status, OrderNo: unit.CustomID, ProviderTradeNo: result.ID, ProviderRequestID: reference, Currency: reported.Currency, AmountMinor: minor, AckBody: "ok"}, nil
}
func (d *Driver) Query(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.QueryReq) (*outbound.QueryResp, error) {
	var result order
	if err := d.call(ctx, cfg, http.MethodGet, "/v2/checkout/orders/"+url.PathEscape(in.ProviderTradeNo), "", nil, &result); err != nil {
		return nil, err
	}
	return fromOrder(result)
}
func (d *Driver) VerifyWebhook(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
	if !json.Valid(in.Body) {
		return nil, outbound.ErrSignature
	}
	data := map[string]any{"webhook_id": text(cfg, "webhook_id")}
	for _, p := range [][2]string{{"transmission_id", "PayPal-Transmission-Id"}, {"transmission_time", "PayPal-Transmission-Time"}, {"cert_url", "PayPal-Cert-Url"}, {"auth_algo", "PayPal-Auth-Algo"}, {"transmission_sig", "PayPal-Transmission-Sig"}} {
		value := in.Header.Get(p[1])
		if value == "" {
			return nil, outbound.ErrSignature
		}
		data[p[0]] = value
	}
	// 先校验回调时间戳新鲜度（±10 分钟），防止历史捕获载荷被无限重放并触发出站 API 调用。
	rawTS, _ := data["transmission_time"].(string)
	if ts, err := time.Parse(time.RFC3339, rawTS); err != nil {
		return nil, outbound.ErrSignature
	} else if delta := time.Since(ts); delta > 10*time.Minute || delta < -10*time.Minute {
		return nil, outbound.ErrSignature
	}
	metadata, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	payload := append(metadata[:len(metadata)-1], []byte(`,"webhook_event":`)...)
	payload = append(payload, in.Body...)
	payload = append(payload, '}')
	var proof struct {
		Status string `json:"verification_status"`
	}
	if err := d.call(ctx, cfg, http.MethodPost, "/v1/notifications/verify-webhook-signature", "", payload, &proof); err != nil || proof.Status != "SUCCESS" {
		return nil, outbound.ErrSignature
	}
	var event struct {
		Type     string `json:"event_type"`
		Resource struct {
			ID         string
			Additional struct {
				IDs struct {
					OrderID string `json:"order_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
		}
	}
	if err := json.Unmarshal(in.Body, &event); err != nil {
		return nil, err
	}
	switch event.Type {
	case "PAYMENT.CAPTURE.REFUNDED", "PAYMENT.REFUND.PENDING", "PAYMENT.REFUND.FAILED":
		return d.QueryRefund(ctx, cfg, event.Resource.ID)
	case "CHECKOUT.ORDER.APPROVED":
		out, err := d.Query(ctx, cfg, &outbound.QueryReq{ProviderTradeNo: event.Resource.ID})
		if err != nil {
			return nil, err
		}
		if out.EventType == outbound.EventPending {
			out.EventType = outbound.EventApproved
		}
		return out, nil
	case "PAYMENT.CAPTURE.COMPLETED":
		if event.Resource.Additional.IDs.OrderID == "" {
			return nil, outbound.ErrGateway
		}
		return d.Query(ctx, cfg, &outbound.QueryReq{ProviderTradeNo: event.Resource.Additional.IDs.OrderID})
	default:
		return &outbound.WebhookEvent{AckBody: "ok"}, nil
	}
}

// Capture 仅在支付服务核对本地预先登记的订单与金额后调用。
func (d *Driver) Capture(ctx context.Context, cfg outbound.ChannelRuntimeConfig, provider, key string) (*outbound.WebhookEvent, error) {
	var result order
	if err := d.call(ctx, cfg, http.MethodPost, "/v2/checkout/orders/"+url.PathEscape(provider)+"/capture", key, map[string]any{}, &result); err != nil {
		return nil, err
	}
	return fromOrder(result)
}
func (*Driver) SupportsRefund() bool { return true }
func (d *Driver) Refund(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.RefundReq) (*outbound.RefundResp, error) {
	ref := in.ProviderRequestID
	if ref == "" {
		o, err := d.Query(ctx, cfg, &outbound.QueryReq{ProviderTradeNo: in.ProviderTradeNo})
		if err != nil {
			return nil, err
		}
		ref = o.ProviderRequestID
	}
	if ref == "" {
		return nil, outbound.ErrGateway
	}
	body := map[string]any{"amount": amount{Currency: in.Currency, Value: outbound.FormatDecimal(in.AmountMinor, in.Currency)}}
	if in.RefundID != "" {
		body["invoice_id"] = in.RefundID
	}
	var result refundDetail
	if err := d.call(ctx, cfg, http.MethodPost, "/v2/payments/captures/"+url.PathEscape(ref)+"/refund", in.RefundNo, body, &result); err != nil {
		return nil, err
	}
	e, err := result.event()
	if err != nil || e.AmountMinor != in.AmountMinor || !strings.EqualFold(e.Currency, in.Currency) || e.RefundID != "" && e.RefundID != in.RefundID || e.ProviderRequestID != "" && e.ProviderRequestID != ref {
		return nil, outbound.ErrGateway
	}
	return e.RefundResult(), nil
}

type refundDetail struct {
	capture
	InvoiceID string `json:"invoice_id"`
	Links     []struct{ Rel, Href string }
}

func (r refundDetail) event() (*outbound.WebhookEvent, error) {
	value, err := outbound.ParseToMinor(r.Amount.Value, r.Amount.Currency)
	if err != nil || value <= 0 || r.ID == "" {
		return nil, outbound.ErrGateway
	}
	e := &outbound.WebhookEvent{IsRefund: true, RefundID: r.InvoiceID, ProviderTradeNo: r.ID, AmountMinor: value, Currency: r.Amount.Currency, AckBody: "ok"}
	for _, link := range r.Links {
		if link.Rel == "up" {
			u, err := url.Parse(link.Href)
			if err != nil || !strings.HasPrefix(u.Path, "/v2/payments/captures/") {
				return nil, outbound.ErrGateway
			}
			e.ProviderRequestID = strings.TrimPrefix(u.Path, "/v2/payments/captures/")
		}
	}
	switch r.Status {
	case "COMPLETED":
		e.EventType = outbound.EventRefunded
	case "FAILED", "CANCELLED":
		e.EventType = outbound.EventFailed
	case "PENDING":
		e.EventType = outbound.EventPending
	default:
		return nil, outbound.ErrGateway
	}
	return e, nil
}

func (d *Driver) QueryRefund(ctx context.Context, cfg outbound.ChannelRuntimeConfig, id string) (*outbound.WebhookEvent, error) {
	if id == "" {
		return nil, outbound.ErrGateway
	}
	var result refundDetail
	if err := d.call(ctx, cfg, http.MethodGet, "/v2/payments/refunds/"+url.PathEscape(id), "", nil, &result); err != nil {
		return nil, err
	}
	if result.ID != id {
		return nil, outbound.ErrGateway
	}
	return result.event()
}
