package feature

import (
	"context"
	"sync"
	"testing"

	paymentdto "go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
	"go_wp/internal/module/payment/outbound/drivers"
	paymentservice "go_wp/internal/module/payment/service"
	"go_wp/public/test/support"
)

type spyInitiateCall struct {
	ChannelCode    string
	IdempotencyKey string
}

type retrySpyGateway struct {
	outbound.Gateway
	mu    sync.Mutex
	calls []spyInitiateCall
}

func (g *retrySpyGateway) Initiate(ctx context.Context, cfg outbound.ChannelRuntimeConfig, req *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	g.mu.Lock()
	g.calls = append(g.calls, spyInitiateCall{
		ChannelCode:    cfg.Code,
		IdempotencyKey: req.IdempotencyKey,
	})
	g.mu.Unlock()
	return g.Gateway.Initiate(ctx, cfg, req)
}

func TestPaymentInitiateRetryAfterFailedAndCancelled(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "8d3a8a5f-9e12-40d4-9b7a-3f8026f72a11"
	support.SeedProjectRow(t, db, project, "支付重试测试")

	baseMock := drivers.All()["mock"]
	if baseMock == nil {
		t.Fatal("missing mock gateway driver")
	}
	spy := &retrySpyGateway{Gateway: baseMock}
	s := paymentservice.NewService(db, nil, map[string]outbound.Gateway{"mock": spy}, "cipher-test-key")

	for _, ch := range []*paymentdto.ChannelWriteReq{
		{
			ProjectID: project, Code: "mock_a", Driver: "mock", Title: "Mock A",
			Mode: "sandbox", Enabled: true, FeeRateBPS: 100, FeeFixedCents: 10,
		},
		{
			ProjectID: project, Code: "mock_b", Driver: "mock", Title: "Mock B",
			Mode: "sandbox", Enabled: true, FeeRateBPS: 250, FeeFixedCents: 30,
		},
	} {
		if err := s.SaveChannel(t.Context(), ch); err != nil {
			t.Fatalf("save channel %s: %v", ch.Code, err)
		}
	}

	if err := db.Exec("INSERT INTO orders (id, project_id, order_no, currency, total) VALUES (77, ?, 'PAY-RETRY-77', 'USD', 5000)", project).Error; err != nil {
		t.Fatal(err)
	}

	act1, err := s.Initiate(t.Context(), &paymentdto.InitiateReq{
		ProjectID: project, ChannelCode: "mock_a", OrderID: 77, OrderNo: "PAY-RETRY-77", Currency: "USD", AmountMinor: 5000,
	})
	if err != nil || act1 == nil {
		t.Fatalf("initial Initiate failed: %v", err)
	}

	if err := db.Exec(`
		UPDATE payment_transactions
		SET status = 'failed', error_code = 'card_declined', error_message = 'declined',
		    provider_trade_no = 'old-trade', provider_request_id = 'old-req'
		WHERE project_id = ? AND order_id = 77
	`, project).Error; err != nil {
		t.Fatal(err)
	}

	// Retry from failed while switching payment channel.
	act2, err := s.Initiate(t.Context(), &paymentdto.InitiateReq{
		ProjectID: project, ChannelCode: "mock_b", OrderID: 77, OrderNo: "PAY-RETRY-77", Currency: "USD", AmountMinor: 5000,
	})
	if err != nil || act2 == nil {
		t.Fatalf("retry after failed failed: %v", err)
	}

	var tx model.Transaction
	if err := db.Where("project_id = ? AND order_id = 77", project).First(&tx).Error; err != nil {
		t.Fatal(err)
	}
	if tx.Status != "requires_action" || tx.ChannelCode != "mock_b" || tx.Driver != "mock" {
		t.Fatalf("unexpected retried tx state: status=%s channel=%s driver=%s", tx.Status, tx.ChannelCode, tx.Driver)
	}
	if tx.ErrorCode != "" || tx.ErrorMessage != "" {
		t.Fatalf("expected old error fields cleared, got code=%q msg=%q", tx.ErrorCode, tx.ErrorMessage)
	}
	if tx.FeeRateBPS != 250 || tx.FeeFixedCents != 30 {
		t.Fatalf("expected updated fee settings (250/30), got %d/%d", tx.FeeRateBPS, tx.FeeFixedCents)
	}
	if tx.ProviderTradeNo == "old-trade" || tx.ProviderRequestID == "old-req" {
		t.Fatalf("expected old provider identifiers cleared, got trade=%q req=%q", tx.ProviderTradeNo, tx.ProviderRequestID)
	}

	// Retry from cancelled back to mock_a.
	if err := db.Exec("UPDATE payment_transactions SET status = 'cancelled' WHERE project_id = ? AND order_id = 77", project).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Initiate(t.Context(), &paymentdto.InitiateReq{
		ProjectID: project, ChannelCode: "mock_a", OrderID: 77, OrderNo: "PAY-RETRY-77", Currency: "USD", AmountMinor: 5000,
	}); err != nil {
		t.Fatalf("retry after cancelled failed: %v", err)
	}
	var txAfterCancelled model.Transaction
	if err := db.Where("project_id = ? AND order_id = 77", project).First(&txAfterCancelled).Error; err != nil {
		t.Fatal(err)
	}
	if txAfterCancelled.Status != "requires_action" || txAfterCancelled.ChannelCode != "mock_a" {
		t.Fatalf("unexpected state after cancelled retry: status=%s channel=%s", txAfterCancelled.Status, txAfterCancelled.ChannelCode)
	}

	spy.mu.Lock()
	defer spy.mu.Unlock()
	if len(spy.calls) != 3 {
		t.Fatalf("expected 3 gateway Initiate calls, got %d", len(spy.calls))
	}
	if spy.calls[1].IdempotencyKey == spy.calls[0].IdempotencyKey ||
		spy.calls[2].IdempotencyKey == spy.calls[1].IdempotencyKey ||
		spy.calls[2].IdempotencyKey == spy.calls[0].IdempotencyKey {
		t.Fatalf("expected fresh IdempotencyKey on each retry, got %+v", spy.calls)
	}
}
