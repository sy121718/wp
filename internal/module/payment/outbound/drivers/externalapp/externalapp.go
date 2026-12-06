package externalapp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go_wp/internal/module/payment/outbound"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/httpclient/ssrf"
)

// Driver 实现外部支付应用协议。
type Driver struct {
	client *http.Client
	now    func() time.Time
}

// New 构造只连接公网地址且禁止重定向的客户端。
func New() *Driver {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		TLSHandshakeTimeout: 5 * time.Second,
		IdleConnTimeout:     30 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, ssrf.ErrUnresolvable
			}
			for _, ip := range ips {
				if ip.Zone != "" || ssrf.IsForbiddenIP(ip.IP) {
					return nil, ssrf.ErrForbidden
				}
			}
			for _, ip := range ips {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
				if err == nil {
					return conn, nil
				}
			}
			return nil, outbound.ErrGateway
		},
	}
	return &Driver{client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, now: time.Now}
}

// NewWithTransport 构造使用指定传输层的驱动，仍禁止跟随重定向。
func NewWithTransport(transport http.RoundTripper) *Driver {
	driver := New()
	if transport != nil {
		driver.client.Transport = transport
	}
	return driver
}

func (*Driver) Driver() string { return "external_app" }
func (*Driver) Spec() outbound.DriverSpec {
	return outbound.DriverSpec{Driver: "external_app", LabelKey: "extapp", Title: "External App", ActionMode: "redirect", Fields: []outbound.ConfigField{
		{Key: "app_base_url", LabelKey: "appbaseurl", Kind: "text", Required: true},
		{Key: "shared_secret", LabelKey: "sharedsecret", Kind: "secret", Secret: true, Required: true},
		{Key: "timeout_seconds", LabelKey: "payTimeout", Kind: "number", Default: "10"},
		{Key: "supports_refund", LabelKey: "refundable", Kind: "select", Options: []string{"false", "true"}, Default: "false"},
	}}
}

func configString(pub map[string]any, key string) string { value, _ := pub[key].(string); return value }

func baseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, outbound.ErrInvalidConfig
	}
	return u, nil
}

func (d *Driver) ValidateConfig(pub map[string]any, sec map[string]string) error {
	if _, err := baseURL(configString(pub, "app_base_url")); err != nil || len(sec["shared_secret"]) < 16 {
		return outbound.ErrInvalidConfig
	}
	if raw := configString(pub, "timeout_seconds"); raw != "" {
		timeout, err := strconv.Atoi(raw)
		if err != nil || timeout < 1 || timeout > 30 {
			return outbound.ErrInvalidConfig
		}
	}
	return nil
}

func (d *Driver) TestConnection(ctx context.Context, cfg outbound.ChannelRuntimeConfig) error {
	if err := d.ValidateConfig(cfg.Public, cfg.Secrets); err != nil {
		return err
	}
	return ssrf.Check(ctx, configString(cfg.Public, "app_base_url"), "https")
}

func signed(secret, timestamp string, body []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return mac.Sum(nil)
}

func (d *Driver) call(ctx context.Context, cfg outbound.ChannelRuntimeConfig, path string, in, out any) error {
	if err := d.ValidateConfig(cfg.Public, cfg.Secrets); err != nil {
		return err
	}
	u, _ := baseURL(configString(cfg.Public, "app_base_url"))
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawPath = ""
	seconds, err := strconv.Atoi(configString(cfg.Public, "timeout_seconds"))
	if err != nil {
		seconds = 10
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	stamp := strconv.FormatInt(d.now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GWP-Timestamp", stamp)
	req.Header.Set("X-GWP-Channel", cfg.Code)
	req.Header.Set("X-GWP-Signature", hex.EncodeToString(signed(cfg.Secrets["shared_secret"], stamp, body)))
	res, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return outbound.ErrGateway
	}
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit {
		return outbound.ErrGateway
	}
	return json.Unmarshal(data, out)
}

func (d *Driver) Initiate(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	body := map[string]any{"project_id": cfg.ProjectID, "channel_code": cfg.Code, "mode": cfg.Mode, "order_no": in.OrderNo, "currency": in.Currency, "amount_minor": in.AmountMinor, "amount_decimal": outbound.FormatDecimal(in.AmountMinor, in.Currency), "customer": in.Customer, "billing": in.Billing, "shipping": in.Shipping, "items": in.Items, "return_url": in.ReturnURL, "cancel_url": in.CancelURL, "notify_url": in.NotifyURL}
	var result struct {
		outbound.PaymentAction
		ProviderTradeNo string `json:"provider_trade_no"`
	}
	if err := d.call(ctx, cfg, "/initiate", body, &result); err != nil {
		return nil, err
	}
	if result.ProviderTradeNo == "" || outbound.ValidateAction(d.Driver(), result.PaymentAction) != nil {
		return nil, outbound.ErrGateway
	}
	return &outbound.InitiateResp{Action: result.PaymentAction, ProviderTradeNo: result.ProviderTradeNo, Currency: in.Currency, AmountMinor: in.AmountMinor}, nil
}

func (d *Driver) VerifyWebhook(_ context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
	stamp := in.Header.Get("X-GWP-Timestamp")
	unix, err := strconv.ParseInt(stamp, 10, 64)
	now := d.now().Unix()
	secret := cfg.Secrets["shared_secret"]
	if len(secret) < 16 || err != nil || unix < now-300 || unix > now+300 || in.Header.Get("X-GWP-Channel") != cfg.Code {
		return nil, outbound.ErrSignature
	}
	signature, err := hex.DecodeString(in.Header.Get("X-GWP-Signature"))
	if err != nil || !hmac.Equal(signature, signed(secret, stamp, in.Body)) {
		return nil, outbound.ErrSignature
	}
	var event struct {
		ProjectID       string `json:"project_id"`
		ChannelCode     string `json:"channel_code"`
		EventType       string `json:"event_type"`
		RefundNo        string `json:"refund_no"`
		OrderNo         string `json:"order_no"`
		ProviderTradeNo string `json:"provider_trade_no"`
		Currency        string `json:"currency"`
		AmountMinor     int64  `json:"amount_minor"`
	}
	if err := json.Unmarshal(in.Body, &event); err != nil || event.ProjectID != cfg.ProjectID || event.ChannelCode != cfg.Code {
		return nil, outbound.ErrSignature
	}
	return &outbound.WebhookEvent{ProjectID: event.ProjectID, ChannelCode: event.ChannelCode, EventType: event.EventType, RefundNo: event.RefundNo, OrderNo: event.OrderNo, ProviderTradeNo: event.ProviderTradeNo, Currency: event.Currency, AmountMinor: event.AmountMinor, AckBody: "ok"}, nil
}

func (*Driver) Query(context.Context, outbound.ChannelRuntimeConfig, *outbound.QueryReq) (*outbound.QueryResp, error) {
	return nil, outbound.ErrUnsupported
}
func (*Driver) SupportsRefund() bool { return true }
func (d *Driver) Refund(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.RefundReq) (*outbound.RefundResp, error) {
	if configString(cfg.Public, "supports_refund") != "true" {
		return nil, outbound.ErrUnsupported
	}
	body := map[string]any{"project_id": cfg.ProjectID, "channel_code": cfg.Code, "mode": cfg.Mode, "order_no": in.OrderNo, "provider_trade_no": in.ProviderTradeNo, "refund_no": in.RefundNo, "currency": in.Currency, "amount_minor": in.AmountMinor, "reason": in.Reason}
	var result outbound.RefundResp
	if err := d.call(ctx, cfg, "/refund", body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
