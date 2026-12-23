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
	// 端点 API 版本可能与 SDK 内置版本不同步，验签时忽略版本差异但保留时间戳容差校验。
	signed, err := webhook.ConstructEventWithOptions(in.Body, in.Header.Get("Stripe-Signature"), cfg.Secrets["webhook_secret"], webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil || signed.Livemode != (cfg.Mode == "live") {
		return nil, outbound.ErrSignature
	}
	if signed.Data == nil {
		return nil, outbound.ErrGateway
	}
	switch signed.Type {
	case stripeapi.EventTypeRefundCreated, stripeapi.EventTypeRefundUpdated, stripeapi.EventTypeRefundFailed, stripeapi.EventTypeChargeRefundUpdated:
		var refund stripeapi.Refund
		if err := json.Unmarshal(signed.Data.Raw, &refund); err != nil {
			return nil, err
		}
		return refundEvent(&refund)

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
	params.Metadata = map[string]string{"refund_id": in.RefundID, "refund_no": in.RefundNo, "order_no": in.OrderNo}
	params.SetIdempotencyKey(in.RefundNo)
	refund, err := d.client(cfg.Secrets["secret_key"]).V1Refunds.Create(ctx, params)
	if err != nil {
		return nil, err
	}
	if refund.Amount != in.AmountMinor || !strings.EqualFold(string(refund.Currency), in.Currency) || refund.PaymentIntent == nil || refund.PaymentIntent.ID != ref {
		return nil, outbound.ErrGateway
	}
	event, err := refundEvent(refund)
	if err != nil {
		return nil, err
	}
	return event.RefundResult(), nil
}

func refundEvent(refund *stripeapi.Refund) (*outbound.WebhookEvent, error) {
	if refund.ID == "" || refund.Amount <= 0 || refund.Currency == "" {
		return nil, outbound.ErrGateway
	}
	e := &outbound.WebhookEvent{IsRefund: true, RefundID: refund.Metadata["refund_id"], RefundNo: refund.Metadata["refund_no"], OrderNo: refund.Metadata["order_no"], ProviderTradeNo: refund.ID, Currency: string(refund.Currency), AmountMinor: refund.Amount, AckBody: "ok"}
	if refund.PaymentIntent != nil {
		e.ProviderRequestID = refund.PaymentIntent.ID
	}
	switch refund.Status {
	case stripeapi.RefundStatusSucceeded:
		e.EventType = outbound.EventRefunded
	case stripeapi.RefundStatusFailed, stripeapi.RefundStatusCanceled:
		e.EventType = outbound.EventFailed
	case stripeapi.RefundStatusPending, stripeapi.RefundStatusRequiresAction:
		e.EventType = outbound.EventPending
	default:
		return nil, outbound.ErrGateway
	}
	return e, nil
}

func (d Driver) QueryRefund(ctx context.Context, cfg outbound.ChannelRuntimeConfig, id string) (*outbound.WebhookEvent, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	refund, err := d.client(cfg.Secrets["secret_key"]).V1Refunds.Retrieve(ctx, id, nil)
	if err != nil {
		return nil, err
	}
	if refund.ID != id {
		return nil, outbound.ErrGateway
	}
	return refundEvent(refund)
}
