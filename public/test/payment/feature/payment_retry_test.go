package feature

import (
	"context"
	"net/url"
	"sync"
	"testing"
	"time"

	orderservice "go_wp/internal/module/order/service"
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
	ledger := orderservice.NewService(orderservice.ServiceDeps{DB: db})
	s := paymentservice.NewService(db, ledger, map[string]outbound.Gateway{"mock": spy}, "cipher-test-key")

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

	host := seedCashierOrder(t, db, project, 77, "PAY-RETRY-77", 5000)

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
	if act2.RedirectURL != "" {
		u, perr := url.Parse(act2.RedirectURL)
		if perr != nil || u.Query().Get("ref") != tx.ID {
			t.Fatalf("重试模拟支付 RedirectURL 的 ref 应保持交易主键 %q，得到 %q (%v)", tx.ID, act2.RedirectURL, perr)
		}
		if _, cerr := s.MockCashier(t.Context(), host, project, "mock_b", u.Query().Get("ref")); cerr != nil {
			t.Fatalf("重试后的模拟收银台应可正常打开: %v", cerr)
		}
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

type uncertainInitiator struct {
	outbound.Gateway
	calls    int
	mismatch bool
}

func (g *uncertainInitiator) Initiate(ctx context.Context, cfg outbound.ChannelRuntimeConfig, req *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	g.calls++
	if req.OrderID == 81 {
		return nil, context.DeadlineExceeded
	}
	out, err := g.Gateway.Initiate(ctx, cfg, req)
	if g.mismatch {
		out.AmountMinor++
	}
	return out, err
}

func TestInitiateKnownFailureAndUnknownOutcome(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "7a63c5db-9804-4264-aa34-9987b66a2856"
	support.SeedProjectRow(t, db, project, "支付发起失败")
	host := seedCashierOrder(t, db, project, 80, "ORD80", 500)
	ledger := orderservice.NewService(orderservice.ServiceDeps{DB: db})
	spy := &uncertainInitiator{Gateway: drivers.All()["mock"]}
	gateways := map[string]outbound.Gateway{"mock": spy}
	s := paymentservice.NewService(db, ledger, gateways, "test-cipher")
	if err := s.SaveChannel(t.Context(), &paymentdto.ChannelWriteReq{ProjectID: project, Code: "mock", Driver: "mock", Title: "Mock", Mode: "sandbox", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	req := &paymentdto.InitiateReq{ProjectID: project, ChannelCode: "mock", OrderID: 80, OrderNo: "ORD80", Currency: "USD", AmountMinor: 500, ReturnURL: "%zz"}
	assertState := func(status, code string, calls int) model.Transaction {
		t.Helper()
		var tx model.Transaction
		if err := db.Where("order_id=?", req.OrderID).Take(&tx).Error; err != nil || tx.Status != status || tx.ErrorCode != code || spy.calls != calls {
			t.Fatalf("%s 状态%s 错误%s 发起%d %v", req.OrderNo, tx.Status, tx.ErrorCode, spy.calls, err)
		}
		return tx
	}
	if _, err := s.Initiate(ctx, req); err == nil {
		t.Fatal("非法回跳地址应拒绝")
	}
	before := assertState("failed", "invalid_url", 0)
	req.ReturnURL = ""
	saved, err := model.NewStore(db).Channels(ctx, project)
	if err != nil || len(saved) != 1 {
		t.Fatal(err)
	}
	if err := db.Model(&model.Channel{}).Where("project_id=?", project).Update("encrypted_secrets", "bad").Error; err != nil {
		t.Fatal(err)
	}
	s = paymentservice.NewService(db, ledger, gateways, "test-cipher")
	if _, err := s.Initiate(ctx, req); err == nil {
		t.Fatal("错误配置不得外发")
	}
	assertState("failed", "runtime_config_error", 0)
	if err := db.Model(&model.Channel{}).Where("project_id=?", project).Update("encrypted_secrets", saved[0].EncryptedSecrets).Error; err != nil {
		t.Fatal(err)
	}
	s = paymentservice.NewService(db, ledger, gateways, "test-cipher")
	act, err := s.Initiate(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(act.RedirectURL)
	if err != nil || u.Query().Get("ref") != before.ID {
		t.Fatalf("本地失败重试不得更换原交易标识 %v", err)
	}
	assertState("requires_action", "", 1)
	if _, err := s.MockCashier(ctx, host, project, "mock", before.ID); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		id       uint64
		no, code string
		calls    int
	}{{81, "ORD81", "gateway_failed", 2}, {82, "ORD82", "gateway_mismatch", 3}} {
		req.OrderID, req.OrderNo = test.id, test.no
		spy.mismatch = test.id == 82
		if _, err := s.Initiate(ctx, req); err == nil {
			t.Fatal("网关未知状态不得成功")
		}
		assertState("pending", test.code, test.calls)
		if err := db.Model(&model.Transaction{}).Where("order_id=?", test.id).Update("update_time", time.Now().Add(-time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := s.Initiate(ctx, req); err == nil {
			t.Fatal("网关未知状态不可重发")
		}
		assertState("pending", test.code, test.calls)
	}
}

type staleHookGateway struct {
	outbound.Gateway
	onInitiate func() error
}

func (g *staleHookGateway) Initiate(ctx context.Context, cfg outbound.ChannelRuntimeConfig, req *outbound.InitiateReq) (*outbound.InitiateResp, error) {
	out, err := g.Gateway.Initiate(ctx, cfg, req)
	if g.onInitiate != nil {
		if herr := g.onInitiate(); herr != nil {
			return nil, herr
		}
	}
	return out, err
}

func TestPaymentStaleInitiateDoesNotOverwriteNewAttemptAndDetailUUIDAndWebhookLogGuard(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "2f3a8a5f-9e12-40d4-9b7a-3f8026f72b22"
	support.SeedProjectRow(t, db, project, "支付并发与边界测试")
	ctx := t.Context()

	var gw *staleHookGateway
	s := paymentservice.NewService(db, nil, map[string]outbound.Gateway{"mock": nil}, "cipher-test-key")
	gw = &staleHookGateway{Gateway: drivers.All()["mock"]}
	s = paymentservice.NewService(db, nil, map[string]outbound.Gateway{"mock": gw}, "cipher-test-key")
	for _, code := range []string{"mock_a", "mock_b"} {
		if err := s.SaveChannel(ctx, &paymentdto.ChannelWriteReq{
			ProjectID: project, Code: code, Driver: "mock", Title: code, Mode: "sandbox", Enabled: true,
		}); err != nil {
			t.Fatal(err)
		}
	}
	var chB model.Channel
	if err := db.Where("project_id = ? AND code = 'mock_b'", project).Take(&chB).Error; err != nil {
		t.Fatal(err)
	}
	gw.onInitiate = func() error {
		// 模拟旧请求尚未返回时，该行已被并发新重试切到 mock_b 并更新为 requires_action。
		return db.Exec(`
			UPDATE payment_transactions
			SET channel_id = ?, channel_code = 'mock_b', status = 'requires_action',
			    provider_trade_no = 'new-trade-b', action_type = 'redirect', update_time = ?
			WHERE project_id = ? AND order_id = 99
		`, chB.ID, time.Now().Add(time.Second).Truncate(time.Microsecond), project).Error
	}
	if _, err := s.Initiate(ctx, &paymentdto.InitiateReq{
		ProjectID: project, ChannelCode: "mock_a", OrderID: 99, OrderNo: "ORD-STALE-99", Currency: "USD", AmountMinor: 1000,
	}); err == nil {
		t.Fatal("旧发起响应遇到行已被新重试接管时必须拒绝覆写")
	}
	var after model.Transaction
	if err := db.Where("project_id = ? AND order_id = 99", project).Take(&after).Error; err != nil {
		t.Fatal(err)
	}
	if after.ChannelCode != "mock_b" || after.ProviderTradeNo != "new-trade-b" {
		t.Fatalf("旧发起响应覆盖了新交易: %+v", after)
	}

	// BUG-352: 非法 UUID 不应触发 DB 500。
	if _, err := s.Detail(ctx, project, "transaction", "not-a-uuid"); err == nil {
		t.Fatal("非法 id 应返回参数错误")
	}

	// BUG-353: 不存在的通道回调不得污染 payment_webhook_logs。
	var beforeLogs int64
	if err := db.Model(&model.WebhookLog{}).Where("project_id = ?", project).Count(&beforeLogs).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.HandleWebhook(ctx, project, "no_such_channel", &outbound.RawWebhookReq{
		Direction: "webhook",
		Body:      []byte(`{"fake":true}`),
	}); err == nil {
		t.Fatal("不存在的通道应返回错误")
	}
	var afterLogs int64
	if err := db.Model(&model.WebhookLog{}).Where("project_id = ?", project).Count(&afterLogs).Error; err != nil {
		t.Fatal(err)
	}
	if afterLogs != beforeLogs {
		t.Fatalf("不存在通道的回调不得写入日志表: before=%d after=%d", beforeLogs, afterLogs)
	}
}
