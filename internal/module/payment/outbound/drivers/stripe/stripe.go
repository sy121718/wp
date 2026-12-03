package stripe

import (
	"context"
	"strings"
	"time"

	stripeapi "github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/webhook"
	"go_wp/internal/module/payment/outbound"
	json "go_wp/pkg/jsonx"
)

// Driver 使用每通道独立的 Stripe 客户端。
type Driver struct{ backends *stripeapi.Backends }

func (d Driver) client(key string) *stripeapi.Client {
	if d.backends != nil {
		return stripeapi.NewClient(key, stripeapi.WithBackends(d.backends))
	}
	return stripeapi.NewClient(key)
}

func (Driver) Driver() string { return "stripe" }
func (Driver) Spec() outbound.DriverSpec {
	return outbound.DriverSpec{Driver: "stripe", LabelKey: "stripe", Title: "Stripe", ActionMode: "redirect", Fields: []outbound.ConfigField{
		{Key: "publishable_key", LabelKey: "publishkey", Kind: "text"},
		{Key: "secret_key", LabelKey: "secretkey", Kind: "secret", Secret: true, Required: true},
		{Key: "webhook_secret", LabelKey: "webhookkey", Kind: "secret", Secret: true, Required: true},
	}}
}
func (Driver) ValidateConfig(_ map[string]any, sec map[string]string) error {
	if !strings.HasPrefix(sec["secret_key"], "sk_") && !strings.HasPrefix(sec["secret_key"], "rk_") || !strings.HasPrefix(sec["webhook_secret"], "whsec_") {
		return outbound.ErrInvalidConfig
	}
	return nil
}
func (d Driver) TestConnection(ctx context.Context, cfg outbound.ChannelRuntimeConfig) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := d.client(cfg.Secrets["secret_key"]).V1Balance.Retrieve(ctx, nil)
	return err
}
func (d Driver) Initiate(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	params := &stripeapi.CheckoutSessionCreateParams{Mode: stripeapi.String("payment"), SuccessURL: stripeapi.String(in.ReturnURL), CancelURL: stripeapi.String(in.CancelURL), ClientReferenceID: stripeapi.String(in.OrderNo), CustomerEmail: stripeapi.String(in.Customer.Email), LineItems: []*stripeapi.CheckoutSessionCreateLineItemParams{{
		Quantity: stripeapi.Int64(1), PriceData: &stripeapi.CheckoutSessionCreateLineItemPriceDataParams{Currency: stripeapi.String(strings.ToLower(in.Currency)), UnitAmount: stripeapi.Int64(in.AmountMinor), ProductData: &stripeapi.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: stripeapi.String(in.OrderNo)}},
	}}}
	params.SetIdempotencyKey(in.IdempotencyKey)
	session, err := d.client(cfg.Secrets["secret_key"]).V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return nil, err
	}
	if session.ID == "" {
		return nil, outbound.ErrGateway
	}
	return &outbound.InitiateResp{Action: outbound.PaymentAction{Type: "redirect", RedirectURL: session.URL}, ProviderTradeNo: session.ID, Currency: string(session.Currency), AmountMinor: session.AmountTotal}, nil
}
func eventFor(session *stripeapi.CheckoutSession) *outbound.WebhookEvent {
	kind := outbound.EventPending
	if session.PaymentStatus == "paid" && session.Mode == "payment" {
		kind = outbound.EventPaid
	}
	out := &outbound.WebhookEvent{EventType: kind, ProviderTradeNo: session.ID, OrderNo: session.ClientReferenceID, Currency: string(session.Currency), AmountMinor: session.AmountTotal, AckBody: "ok"}
	if session.PaymentIntent != nil {
		out.ProviderRequestID = session.PaymentIntent.ID
	}
	return out
}
func (Driver) VerifyWebhook(_ context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
	if cfg.Secrets["webhook_secret"] == "" {
		return nil, outbound.ErrSignature
	}
	signed, err := webhook.ConstructEvent(in.Body, in.Header.Get("Stripe-Signature"), cfg.Secrets["webhook_secret"])
	if err != nil || signed.Livemode != (cfg.Mode == "live") {
		return nil, outbound.ErrSignature
	}
	switch signed.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded", "checkout.session.async_payment_failed", "checkout.session.expired":
	default:
		return &outbound.WebhookEvent{AckBody: "ok"}, nil
	}
	var session stripeapi.CheckoutSession
	if err := json.Unmarshal(signed.Data.Raw, &session); err != nil {
		return nil, err
	}
	event := eventFor(&session)
	if signed.Type == "checkout.session.async_payment_failed" {
		event.EventType = outbound.EventFailed
	}
	if signed.Type == "checkout.session.expired" {
		event.EventType = outbound.EventCancelled
	}
	return event, nil
}
func (d Driver) Query(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.QueryReq) (*outbound.QueryResp, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	session, err := d.client(cfg.Secrets["secret_key"]).V1CheckoutSessions.Retrieve(ctx, in.ProviderTradeNo, nil)
	if err != nil {
		return nil, err
	}
	return eventFor(session), nil
}
func (Driver) SupportsRefund() bool { return true }
func (d Driver) Refund(ctx context.Context, cfg outbound.ChannelRuntimeConfig, in *outbound.RefundReq) (*outbound.RefundResp, error) {
	ref := in.ProviderRequestID
	if ref == "" {
		event, err := d.Query(ctx, cfg, &outbound.QueryReq{ProviderTradeNo: in.ProviderTradeNo})
		if err != nil {
			return nil, err
		}
		ref = event.ProviderRequestID
	}
	if ref == "" {
		return nil, outbound.ErrGateway
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	params := &stripeapi.RefundCreateParams{PaymentIntent: stripeapi.String(ref), Amount: stripeapi.Int64(in.AmountMinor)}
	params.SetIdempotencyKey(in.RefundNo)
	refund, err := d.client(cfg.Secrets["secret_key"]).V1Refunds.Create(ctx, params)
	if err != nil {
		return nil, err
	}
	return &outbound.RefundResp{Status: string(refund.Status), ProviderRefundNo: refund.ID}, nil
}

// InitiateReplayWindow 是发起超时后允许使用原操作键的保守时限。
func (Driver) InitiateReplayWindow() time.Duration { return 5 * time.Minute }
