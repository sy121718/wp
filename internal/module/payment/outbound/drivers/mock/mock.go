package mock

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"time"

	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/outbound"
	json "go_wp/pkg/jsonx"
)

const (
	// SignatureHeader 是站内模拟收银台触发回调时携带的 HMAC-SHA256 签名请求头。
	SignatureHeader = "X-GWP-Mock-Signature"
	// SigningKeyName 是运行时注入给 mock 驱动的派生签名密钥键名（仅驻留内存，不落库）。
	SigningKeyName = "_mock_hmac"
)

// Driver 实现用于部署后全链路验证的内置模拟支付网关（强制沙箱、默认需管理员手动启用）。
type Driver struct{}

// New 构造模拟支付驱动实例。
func New() Driver { return Driver{} }

func (Driver) Driver() string { return "mock" }

func (Driver) Spec() outbound.DriverSpec {
	return outbound.DriverSpec{
		Driver:     "mock",
		LabelKey:   "mockpay",
		Title:      "Simulated payment",
		ActionMode: paymentdto.ActionRedirect,
		Fields: []outbound.ConfigField{
			{Key: "flow", LabelKey: "mockflow", Kind: "select", Options: []string{"cashier", "instant"}, Default: "cashier", Help: "mockflowhelp"},
			{Key: "refund_outcome", LabelKey: "mockrefund", Kind: "select", Options: []string{"succeeded", "failed"}, Default: "succeeded", Help: "mockrefhelp"},
			{Key: "instructions", LabelKey: "payInstructions", Kind: "textarea"},
		},
	}
}

func configStr(pub map[string]any, key string) string {
	v, _ := pub[key].(string)
	return strings.TrimSpace(v)
}

func (Driver) ValidateConfig(pub map[string]any, _ map[string]string) error {
	switch configStr(pub, "flow") {
	case "", "cashier", "instant":
	default:
		return outbound.ErrInvalidConfig
	}
	switch configStr(pub, "refund_outcome") {
	case "", "succeeded", "failed":
	default:
		return outbound.ErrInvalidConfig
	}
	return nil
}

func (d Driver) TestConnection(_ context.Context, cfg outbound.ChannelRuntimeConfig) error {
	return d.ValidateConfig(cfg.Public, cfg.Secrets)
}

func (d Driver) Initiate(_ context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	if err := d.ValidateConfig(cfg.Public, cfg.Secrets); err != nil {
		return nil, err
	}
	if in == nil || in.IdempotencyKey == "" {
		return nil, outbound.ErrInvalidConfig
	}
	action := outbound.PaymentAction{
		Type:         paymentdto.ActionRedirect,
		RedirectURL:  "/api/site/payments/mock/" + url.PathEscape(cfg.ProjectID) + "/" + url.PathEscape(cfg.Code) + "?ref=" + url.QueryEscape(in.IdempotencyKey),
		Instructions: configStr(cfg.Public, "instructions"),
	}
	if configStr(cfg.Public, "flow") == "instant" {
		action.Type = paymentdto.ActionNone
		action.RedirectURL = ""
	}
	return &outbound.InitiateResp{
		Action:          action,
		ProviderTradeNo: "mock-" + in.IdempotencyKey,
		Currency:        in.Currency,
		AmountMinor:     in.AmountMinor,
	}, nil
}

// Sign 使用派生密钥对模拟事件载荷生成 HMAC-SHA256 十六进制签名。
func Sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

type webhookPayload struct {
	OrderNo         string `json:"order_no"`
	ProviderTradeNo string `json:"provider_trade_no"`
	Currency        string `json:"currency"`
	AmountMinor     int64  `json:"amount_minor"`
	Outcome         string `json:"outcome"`
}

func (Driver) VerifyWebhook(_ context.Context, cfg outbound.ChannelRuntimeConfig, raw *outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
	if raw == nil {
		return nil, outbound.ErrSignature
	}
	key := cfg.Secrets[SigningKeyName]
	if key == "" {
		return nil, outbound.ErrSignature
	}
	want := Sign(key, raw.Body)
	got := strings.TrimSpace(raw.Header.Get(SignatureHeader))
	if got == "" || !hmac.Equal([]byte(strings.ToLower(got)), []byte(want)) {
		return nil, outbound.ErrSignature
	}
	var payload webhookPayload
	if err := json.Unmarshal(raw.Body, &payload); err != nil {
		return nil, outbound.ErrInvalidConfig
	}
	var eventType string
	switch payload.Outcome {
	case "paid":
		eventType = outbound.EventPaid
	case "failed":
		eventType = outbound.EventFailed
	case "cancelled":
		eventType = outbound.EventCancelled
	default:
		return nil, outbound.ErrInvalidConfig
	}
	return &outbound.WebhookEvent{
		EventType:       eventType,
		OrderNo:         payload.OrderNo,
		ProviderTradeNo: payload.ProviderTradeNo,
		ProjectID:       cfg.ProjectID,
		ChannelCode:     cfg.Code,
		Currency:        payload.Currency,
		AmountMinor:     payload.AmountMinor,
		PaidAt:          time.Now(),
		AckBody:         "ok",
	}, nil
}

func (Driver) Query(context.Context, outbound.ChannelRuntimeConfig, *outbound.QueryReq) (*outbound.QueryResp, error) {
	return nil, outbound.ErrUnsupported
}

func (Driver) SupportsRefund() bool { return true }

func (Driver) Refund(_ context.Context, cfg outbound.ChannelRuntimeConfig, req *outbound.RefundReq) (*outbound.RefundResp, error) {
	if configStr(cfg.Public, "refund_outcome") == "failed" {
		return &outbound.RefundResp{Status: "failed"}, nil
	}
	return &outbound.RefundResp{Status: "succeeded", ProviderRefundNo: "mock-refund-" + req.RefundNo}, nil
}
