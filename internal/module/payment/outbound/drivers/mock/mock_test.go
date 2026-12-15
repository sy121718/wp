package mock

import (
	"net/http"
	"testing"

	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/outbound"
)

func TestMockDriverConfigAndInitiate(t *testing.T) {
	d := New()
	if err := d.ValidateConfig(map[string]any{"flow": "cashier", "refund_outcome": "succeeded"}, nil); err != nil {
		t.Fatalf("合法配置被拒绝: %v", err)
	}
	if err := d.ValidateConfig(map[string]any{"flow": "bad"}, nil); err == nil {
		t.Fatal("非法 flow 应报错")
	}
	if err := d.ValidateConfig(map[string]any{"refund_outcome": "bad"}, nil); err == nil {
		t.Fatal("非法 refund_outcome 应报错")
	}

	cfg := outbound.ChannelRuntimeConfig{
		ProjectID: "p-1",
		Code:      "mock_pay",
		Public:    map[string]any{"flow": "cashier", "instructions": "请确认模拟结果"},
	}
	in := &outbound.InitiateReq{OrderNo: "ORD-1", Currency: "USD", AmountMinor: 1200, IdempotencyKey: "tx-1"}
	resp, err := d.Initiate(t.Context(), cfg, in)
	if err != nil {
		t.Fatalf("cashier 发起失败: %v", err)
	}
	if resp.Action.Type != paymentdto.ActionRedirect || resp.Action.RedirectURL != "/api/site/payments/mock/p-1/mock_pay?ref=tx-1" || resp.ProviderTradeNo != "mock-tx-1" {
		t.Fatalf("cashier 返回动作不符合预期: %+v", resp)
	}

	cfg.Public["flow"] = "instant"
	inst, err := d.Initiate(t.Context(), cfg, in)
	if err != nil {
		t.Fatalf("instant 发起失败: %v", err)
	}
	if inst.Action.Type != paymentdto.ActionNone || inst.Action.RedirectURL != "" {
		t.Fatalf("instant 返回动作不符合预期: %+v", inst)
	}
}

func TestMockDriverWebhookAndRefund(t *testing.T) {
	d := New()
	const key = "mock-signing-key"
	cfg := outbound.ChannelRuntimeConfig{
		ProjectID: "p-1",
		Code:      "mock_pay",
		Public:    map[string]any{"refund_outcome": "succeeded"},
		Secrets:   map[string]string{SigningKeyName: key},
	}
	body := []byte(`{"order_no":"ORD-1","provider_trade_no":"mock-tx-1","currency":"USD","amount_minor":1200,"outcome":"paid"}`)
	hdr := make(http.Header)
	hdr.Set(SignatureHeader, Sign(key, body))

	ev, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Header: hdr, Body: body})
	if err != nil || ev.EventType != outbound.EventPaid || ev.OrderNo != "ORD-1" || ev.AmountMinor != 1200 {
		t.Fatalf("合法模拟回调验签失败: %+v err=%v", ev, err)
	}

	badHdr := make(http.Header)
	badHdr.Set(SignatureHeader, "deadbeef")
	if _, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Header: badHdr, Body: body}); err == nil {
		t.Fatal("错误签名应拒绝")
	}

	badOutcome := []byte(`{"order_no":"ORD-1","provider_trade_no":"mock-tx-1","currency":"USD","amount_minor":1200,"outcome":"unknown"}`)
	hdr2 := make(http.Header)
	hdr2.Set(SignatureHeader, Sign(key, badOutcome))
	if _, err := d.VerifyWebhook(t.Context(), cfg, &outbound.RawWebhookReq{Header: hdr2, Body: badOutcome}); err == nil {
		t.Fatal("未知 outcome 应拒绝")
	}

	if !d.SupportsRefund() {
		t.Fatal("mock 驱动应支持原路退款")
	}
	r1, err := d.Refund(t.Context(), cfg, &outbound.RefundReq{RefundReq: paymentdto.RefundReq{RefundNo: "RF-1"}})
	if err != nil || r1.Status != "succeeded" || r1.ProviderRefundNo != "mock-refund-RF-1" {
		t.Fatalf("模拟成功退款异常: %+v err=%v", r1, err)
	}

	cfg.Public["refund_outcome"] = "failed"
	r2, err := d.Refund(t.Context(), cfg, &outbound.RefundReq{RefundReq: paymentdto.RefundReq{RefundNo: "RF-2"}})
	if err != nil || r2.Status != "failed" {
		t.Fatalf("模拟失败退款异常: %+v err=%v", r2, err)
	}
}
