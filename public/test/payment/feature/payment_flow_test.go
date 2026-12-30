package feature

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/google/uuid"
	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	paymenthttp "go_wp/internal/module/payment/http"
	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/internal/module/order/service"
	"go_wp/internal/module/payment/dto"
	"go_wp/internal/module/payment/model"
	"go_wp/internal/module/payment/outbound"
	"go_wp/internal/module/payment/outbound/drivers"
	"go_wp/internal/module/payment/outbound/drivers/externalapp"
	paymentservice "go_wp/internal/module/payment/service"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"
	viewjet "go_wp/pkg/view/jet"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

func TestPaymentConfigEncryptionAuditAndAvailableMethods(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "4f76dea2-8894-40aa-9021-3a777be3901a"
	const secret = "external-test-secret-fixed"
	support.SeedProjectRow(t, db, project, "支付配置")
	s := paymentservice.NewService(db, nil, drivers.All(), "cipher-test-key")
	req := &paymentdto.ChannelWriteReq{ProjectID: project, Code: "ext_checkout", Driver: "external_app", Title: "Checkout", Mode: "sandbox", Enabled: true, Sort: 20, Currencies: []string{"USD"}, MinAmount: 100, MaxAmount: 500, Values: map[string]string{"app_base_url": "https://payments.example.com", "shared_secret": secret}}
	if err := s.SaveChannel(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	store := model.NewStore(db)
	before, err := store.Channels(t.Context(), project)
	if err != nil || len(before) != 1 || before[0].EncryptedSecrets == "" || strings.Contains(before[0].EncryptedSecrets, secret) {
		t.Fatalf("支付凭证没有按预期加密: %v", err)
	}
	req.Values["shared_secret"] = ""
	if err := s.SaveChannel(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	after, err := store.Channels(t.Context(), project)
	if err != nil || len(after) != 1 || after[0].EncryptedSecrets != before[0].EncryptedSecrets {
		t.Fatalf("空提交改变密文: %v", err)
	}
	view, err := s.Admin(t.Context(), &paymentdto.AdminQuery{ProjectID: project, Code: "ext_checkout"}, nil, "form")
	if err != nil {
		t.Fatal(err)
	}
	if view.Selected.Code != "ext_checkout" || len(view.Channels) != 0 || len(view.Drivers) != 0 {
		t.Fatal("编辑只能读取当前渠道")
	}
	for _, bad := range []*paymentdto.AdminQuery{{ProjectID: project, Code: "missing", Driver: "external_app"}, {ProjectID: project, Code: "missing"}, {Driver: "external_app"}} {
		if _, err := s.Admin(t.Context(), bad, nil, "form"); err == nil {
			t.Fatalf("无效配置入口不应打开新建表单 %+v", bad)
		}
	}
	for _, field := range view.Selected.Fields {
		if field.Key == "shared_secret" && field.Value != "********" {
			t.Fatal("支付密钥未脱敏")
		}
	}
	var audits int64
	if err := db.Table("setting_audit_logs").Where("project_id = ? AND module = ?", project, "payment").Count(&audits).Error; err != nil || audits != 2 {
		t.Fatalf("审计行数 %d: %v", audits, err)
	}
	for _, test := range []struct {
		currency string
		amount   int64
		want     int
	}{{"USD", 100, 1}, {"USD", 500, 1}, {"USD", 99, 0}, {"USD", 501, 0}, {"EUR", 200, 0}} {
		list, err := s.ListAvailableChannels(t.Context(), &paymentdto.AvailableQuery{ProjectID: project, Currency: test.currency, AmountMinor: test.amount})
		if err != nil || len(list) != test.want {
			t.Fatalf("筛选 %s/%d 得 %v: %v", test.currency, test.amount, list, err)
		}
	}
}

func TestPaymentExternalReportLandsOrderAndFeeOnce(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "1495fb71-b8b5-4588-ae69-a7f82dd69776"
	const secret = "external-test-secret-fixed"
	support.SeedProjectRow(t, db, project, "回调测试")

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		h := hmac.New(sha256.New, []byte(secret))
		h.Write([]byte(r.Header.Get("X-GWP-Timestamp") + "."))
		h.Write(payload)
		if r.URL.Path != "/initiate" || r.Header.Get("X-GWP-Channel") != "ext_checkout" || r.Header.Get("X-GWP-Signature") != hex.EncodeToString(h.Sum(nil)) {
			t.Error("发起支付未使用正确的协议签名")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"action_type":"redirect","redirect_url":"https://payments.example.com/checkout","provider_trade_no":"provider-10"}`)
	}))
	defer upstream.Close()
	ledger := orderservice.NewService(orderservice.ServiceDeps{DB: db})
	s := paymentservice.NewService(db, ledger, map[string]outbound.Gateway{"external_app": externalapp.NewWithTransport(upstream.Client().Transport)}, "cipher-test-key")
	req := &paymentdto.ChannelWriteReq{ProjectID: project, Code: "ext_checkout", Driver: "external_app", Title: "Checkout", Mode: "sandbox", Enabled: true, FeeRateBPS: 340, FeeFixedCents: 30, Values: map[string]string{"app_base_url": upstream.URL, "shared_secret": secret}}
	if err := s.SaveChannel(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO orders (id, project_id, order_no, currency, total) VALUES (10, ?, 'PAY-10', 'USD', 10000)", project).Error; err != nil {
		t.Fatal(err)
	}
	action, err := s.Initiate(t.Context(), &paymentdto.InitiateReq{ProjectID: project, ChannelCode: req.Code, OrderID: 10, OrderNo: "PAY-10", Currency: "USD", AmountMinor: 10000})
	if err != nil || action == nil || action.RedirectURL != "https://payments.example.com/checkout" {
		t.Fatalf("发起支付结果 %v: %v", action, err)
	}
	request := func(currency string, amount int64, when time.Time, signingKey string) *outbound.RawWebhookReq {
		payload, _ := json.Marshal(map[string]any{"project_id": project, "channel_code": req.Code, "event_type": "paid", "order_no": "PAY-10", "provider_trade_no": "provider-10", "currency": currency, "amount_minor": amount, "card_number": "placeholder-sensitive"})
		stamp := strconv.FormatInt(when.Unix(), 10)
		h := hmac.New(sha256.New, []byte(signingKey))
		h.Write([]byte(stamp + "."))
		h.Write(payload)
		header := make(http.Header)
		header.Set("X-GWP-Timestamp", stamp)
		header.Set("X-GWP-Channel", req.Code)
		header.Set("X-GWP-Signature", hex.EncodeToString(h.Sum(nil)))
		header.Set("Authorization", "placeholder-sensitive")
		return &outbound.RawWebhookReq{Direction: "external_report", Body: payload, Header: header}
	}
	engine := web.New(nil)
	view.InstallOnRouter(engine)
	module := paymenthttp.PaymentModule{Service: s, Deps: paymenthttp.PaymentDeps{Platform: &platform.Platform{Router: engine}}}
	module.Setup()
	report := func(raw *outbound.RawWebhookReq) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/site/payments/external/report", bytes.NewReader(raw.Body))
		req.Header = raw.Header.Clone()
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}
	now := time.Now()
	for _, tc := range []struct {
		in     *outbound.RawWebhookReq
		status int
	}{{request("USD", 10000, now, "wrong"), 401}, {request("USD", 10000, now.Add(-301*time.Second), secret), 401}, {request("USD", 1, now, secret), 400}, {request("EUR", 10000, now, secret), 400}} {
		rec := report(tc.in)
		if rec.Code != tc.status {
			t.Fatalf("拒绝状态应为 %d，实际 %d: %s", tc.status, rec.Code, rec.Body.String())
		}
	}
	var orderStatus string
	if err := db.Table("orders").Where("id = ?", 10).Pluck("status", &orderStatus).Error; err != nil || orderStatus != "pending" {
		t.Fatalf("拒绝回调后订单为 %s: %v", orderStatus, err)
	}
	var wait sync.WaitGroup
	for range 4 {
		wait.Go(func() {
			rec := report(request("USD", 10000, now, secret))
			if rec.Code != 200 || rec.Body.String() != "ok" {
				t.Errorf("合法回调 %d: %q", rec.Code, rec.Body.String())
			}
		})
	}
	wait.Wait()
	if err := db.Table("orders").Where("id = ?", 10).Pluck("status", &orderStatus).Error; err != nil || orderStatus != "paid" {
		t.Fatalf("合法回调未落账: %s %v", orderStatus, err)
	}
	var fees []int64
	if err := db.Table("order_fees").Where("order_id = ? AND kind = ?", 10, "payment_fee").Pluck("amount", &fees).Error; err != nil || len(fees) != 1 || fees[0] != 370 {
		t.Fatalf("手续费应仅记录一次且为 370: %v %v", fees, err)
	}
	var logs []string
	if err := rls.InProjectScope(t.Context(), db, project, func(tx *gorm.DB) error {
		return tx.Table("payment_webhook_logs").Where("direction = ?", "external_report").Pluck("payload_text", &logs).Error
	}); err != nil || len(logs) != 8 {
		t.Fatalf("回调审计行数 %d: %v", len(logs), err)
	}
	for _, log := range logs {
		if strings.Contains(log, "placeholder-sensitive") {
			t.Fatal("回调审计含敏感值")
		}
	}
}

type refundGateway struct {
	outbound.Gateway
	calls      atomic.Int32
	queryCalls atomic.Int32
	event      outbound.WebhookEvent
	pendingID  string
}

func (g *refundGateway) Refund(_ context.Context, _ outbound.ChannelRuntimeConfig, _ *outbound.RefundReq) (*outbound.RefundResp, error) {
	g.calls.Add(1)
	if g.pendingID == "" {
		return nil, context.DeadlineExceeded
	}
	return &outbound.RefundResp{Status: "pending", ProviderRefundNo: g.pendingID}, nil
}
func (g *refundGateway) QueryRefund(context.Context, outbound.ChannelRuntimeConfig, string) (*outbound.WebhookEvent, error) {
	g.queryCalls.Add(1)
	event := g.event
	return &event, nil
}
func (g *refundGateway) VerifyWebhook(context.Context, outbound.ChannelRuntimeConfig, *outbound.RawWebhookReq) (*outbound.WebhookEvent, error) {
	event := g.event
	return &event, nil
}

func TestOriginalRefundWaitsForConfirmationAndSettlesOnce(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "1359eba1-6d27-4edc-8911-65172f611ab2"
	support.SeedProjectRow(t, db, project, "退款测试")
	orders := orderservice.NewService(orderservice.ServiceDeps{DB: db, Projects: projectservice.NewService(db)})
	port := &refundGateway{Gateway: drivers.All()["mock"]}
	gateways := map[string]outbound.Gateway{"mock": port}
	pay := paymentservice.NewService(db, orders, gateways, "refund-fixture")
	orders.LinkRefund(pay)
	if err := pay.SaveChannel(t.Context(), &paymentdto.ChannelWriteReq{ProjectID: project, Code: "mock", Driver: "mock", Title: "Mock", Mode: "sandbox", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	channels, err := model.NewStore(db).Channels(t.Context(), project)
	if err != nil || len(channels) != 1 {
		t.Fatal(err)
	}
	charge := func(id uint64, amount int64) {
		no := "PAY-" + strconv.FormatUint(id, 10)
		now := time.Now()
		if err := db.Create(&model.Transaction{ID: uuid.NewString(), ProjectID: project, ChannelID: channels[0].ID, ChannelCode: "mock", Driver: "mock", Kind: "charge", Status: "succeeded", OrderID: id, OrderNo: no, Currency: "USD", AmountMinor: amount, ProviderTradeNo: "trade-" + no, IdempotencyKey: "charge:" + no, ActionPayload: map[string]any{}, CreateTime: now, UpdateTime: now}).Error; err != nil {
			t.Fatal(err)
		}
	}
	charge(100, 10000)
	charge(102, 10000)
	if err := db.Exec("INSERT INTO orders (id, project_id, order_no, currency, total, status) VALUES (100, ?, 'PAY-100', 'USD', 10000, 'paid')", project).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := db.Table("orders").Create(map[string]any{
		"id": 101, "project_id": project, "order_no": "PAY-101", "currency": "USD", "total": 10000, "status": "completed", "completed_at": now, "frozen_at": now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	for _, original := range []bool{false, true} {
		err := orders.RefundOrder(t.Context(), &orderdto.RefundOrderReq{OrderID: 101, Original: original, Reason: "冻结单"})
		if status, _ := facing.StatusOf(err); status != 409 || port.calls.Load() != 0 {
			t.Fatalf("冻结单应先拒绝、不得外发 %v 调用 %d", err, port.calls.Load())
		}
	}
	if err := db.Table("orders").Create(map[string]any{
		"id": 102, "project_id": project, "order_no": "PAY-102", "currency": "USD", "total": 10000, "status": "paid",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := orders.RefundNoReturn(t.Context(), &orderdto.RefundNoReturnReq{OrderID: 102, ProjectID: project, Amount: 1, Reason: "已有退款"}); err != nil {
		t.Fatal(err)
	}
	if err := orders.RefundOrder(t.Context(), &orderdto.RefundOrderReq{OrderID: 102, Original: true, Reason: "再次全退"}); err == nil || port.calls.Load() != 0 {
		t.Fatalf("超额全退不得外发 %v 调用 %d", err, port.calls.Load())
	}

	// 模拟先收到网关待确认，再收到同一个原路操作的明确结果。
	original := &orderdto.RefundOrderReq{OrderID: 100, Original: true, Reason: "test"}
	if status, _ := facing.StatusOf(orders.RefundOrder(t.Context(), original)); status != 409 {
		t.Fatalf("待确认退款应返回冲突，实际 %d", status)
	}
	if status, _ := facing.StatusOf(orders.RefundOrder(t.Context(), &orderdto.RefundOrderReq{OrderID: 100, Reason: "manual"})); status != 409 {
		t.Fatalf("待确认期间应禁止人工退款，实际 %d", status)
	}

	if err := orders.RefundOrder(t.Context(), original); err == nil || port.calls.Load() != 1 {
		t.Fatalf("未知退款不得重发 %v", err)
	}
	port.event = outbound.WebhookEvent{EventType: outbound.EventRefunded, RefundNo: "order-PAY-100", OrderNo: "PAY-100", ProviderTradeNo: "test-refund-1", Currency: "USD", AmountMinor: 10000}
	webhook := func() error {
		_, err := pay.HandleWebhook(t.Context(), project, "mock", &outbound.RawWebhookReq{})
		return err
	}
	port.event.AmountMinor++
	if err := webhook(); err == nil {
		t.Fatal("不得接受错误金额")
	}
	port.event.AmountMinor--
	port.event.Currency = "EUR"
	if err := webhook(); err == nil {
		t.Fatal("不得接受错误币种")
	}
	port.event.Currency = "USD"
	fail := errors.New("ledger failure")
	if err := db.Callback().Create().Before("gorm:create").Register("test:fail-ledger", func(tx *gorm.DB) {
		if tx.Statement.Table == "order_fees" {
			tx.AddError(fail)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := webhook(); !errors.Is(err, fail) {
		t.Fatalf("应返回订单入账错误 %v", err)
	}
	db.Callback().Create().Remove("test:fail-ledger")
	var refund model.Transaction
	if err := db.Where("order_id=? AND kind=?", 100, "refund").Take(&refund).Error; err != nil || refund.Status != "succeeded" || refund.ActionPayload["settled"] == true {
		t.Fatalf("应保留未入账的成功结果 %+v %v", refund, err)
	}
	pay = paymentservice.NewService(db, orders, gateways, "refund-fixture")
	orders.LinkRefund(pay)
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- webhook() }()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	var count int64
	if err := db.Table("order_fees").Where("order_id=? AND kind=?", 100, "refund").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("重复回执应只入账一次 %d %v", count, err)
	}
	var got struct{ Status, OriginalRefundRef, TransactionID string }
	if err := db.Table("orders").Where("id = ?", 100).Take(&got).Error; err != nil || got.Status != "refunded" || got.OriginalRefundRef != "" || got.TransactionID != "test-refund-1" {
		t.Fatalf("退款结果 %v, %v", got, err)
	}
	if err := orders.RefundOrder(t.Context(), original); err != nil || port.calls.Load() != 1 {
		t.Fatalf("终态重复请求 %v", err)
	}
	for _, id := range []uint64{103, 104, 105, 106, 107} {
		if err := db.Table("orders").Create(map[string]any{"id": id, "project_id": project, "order_no": "PAY-" + strconv.FormatUint(id, 10), "currency": "USD", "total": 10000, "status": "paid"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	charge(103, 8000)
	charge(104, 10000)
	charge(106, 10000)
	for _, id := range []uint64{103, 105} {
		if err := orders.RefundOrder(t.Context(), &orderdto.RefundOrderReq{OrderID: id, Original: true}); err == nil {
			t.Fatal("额度不足或无支付流水应拒绝")
		}
		if err := db.Table("orders").Where("id=?", id).Take(&got).Error; err != nil || got.OriginalRefundRef != "" || got.Status != "paid" || port.calls.Load() != 1 {
			t.Fatalf("预检拒绝不得锁单或外发 %+v %v", got, err)
		}
	}
	for _, id := range []uint64{104, 106} {
		no := "PAY-" + strconv.FormatUint(id, 10)
		port.pendingID = "ref-" + no
		req := &orderdto.RefundOrderReq{OrderID: id, Original: true, Reason: "pending"}
		if err := orders.RefundOrder(t.Context(), req); err == nil {
			t.Fatal("待确认不得成功")
		}
		port.event = outbound.WebhookEvent{IsRefund: true, EventType: outbound.EventFailed, RefundNo: "order-" + no, OrderNo: no, ProviderTradeNo: port.pendingID, Currency: "USD", AmountMinor: 10000}
		want := "paid"
		if id == 106 {
			want = "refunded"
			port.event.EventType = outbound.EventRefunded
		}
		for range 2 {
			if err := orders.RefundOrder(t.Context(), req); (err == nil) != (id == 106) {
				t.Fatalf("查询终态错误 %s %v", no, err)
			}
		}
		if err := db.Table("orders").Where("id=?", id).Take(&got).Error; err != nil || got.OriginalRefundRef != "" || got.Status != want {
			t.Fatalf("回查后未释放订单 %+v %v", got, err)
		}
	}
	if port.calls.Load() != 3 || port.queryCalls.Load() != 2 {
		t.Fatalf("退款/查询次数 %d/%d", port.calls.Load(), port.queryCalls.Load())
	}

	charge(107, 10000)
	if err := db.Table("order_returns").Create(map[string]any{"id": 123, "order_id": 107, "order_no": "PAY-107", "project_id": project, "return_no": "RT-107", "status": "received", "refund_amount": 2400}).Error; err != nil {
		t.Fatal(err)
	}
	port.pendingID = ""
	if _, err := orders.ReceiveReturn(t.Context(), &orderdto.ReturnReceiveReq{ReturnID: 123, Original: true, OperatorID: 72, OperatorName: "operator"}); err == nil {
		t.Fatal("部分退款待确认时不得结案")
	}
	port.event = outbound.WebhookEvent{EventType: outbound.EventRefunded, OrderNo: "PAY-107", RefundNo: "return-RT-107", ProviderTradeNo: "REFUND-107", Currency: "USD", AmountMinor: 2400}
	for range 2 {
		if err := webhook(); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Table("orders").Where("id=?", 107).Take(&got).Error; err != nil || got.Status != "paid" || got.OriginalRefundRef != "" {
		t.Fatalf("部分退款主单 %+v %v", got, err)
	}
	var rt struct{ Status, TransactionID string }
	if err := db.Table("order_returns").Where("id=?", 123).Take(&rt).Error; err != nil || rt.Status != "completed" || rt.TransactionID != "REFUND-107" {
		t.Fatalf("异步退货未结案 %+v %v", rt, err)
	}
	if err := db.Table("order_fees").Where("order_id=? AND kind=? AND reason=? AND amount=? AND operator_name=?", 107, "refund", "RT-107", 2400, "operator").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("退货单应保留原操作人并入账一次 %d %v", count, err)
	}

}

func seedCashierOrder(t *testing.T, db *gorm.DB, project string, id uint64, no string, amount int64) projectcontract.HostBinding {
	t.Helper()
	site := support.SeedDefaultSiteRow(t, db, project)
	if err := db.Table("orders").Create(map[string]any{
		"id": id, "project_id": project, "source_site_id": site, "order_no": no, "currency": "USD", "total": amount,
	}).Error; err != nil {
		t.Fatal(err)
	}
	return projectcontract.HostBinding{ProjectID: project, SiteID: site}
}

func TestPaymentMockCashierInstantAndRefundFlow(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "29bb3118-3f8d-490b-93a2-1eb93409741f"
	support.SeedProjectRow(t, db, project, "模拟支付全链路")

	ledger := orderservice.NewService(orderservice.ServiceDeps{DB: db, Projects: projectservice.NewService(db)})
	s := paymentservice.NewService(db, ledger, drivers.All(), "cipher-test-key")
	ledger.LinkRefund(s)

	// 1. 后台启用 mock 通道（即使误传 mode=live，也必须强制锁定为 sandbox）。
	req := &paymentdto.ChannelWriteReq{
		ProjectID:     project,
		Code:          "mock",
		Driver:        "mock",
		Title:         "模拟支付",
		Mode:          "live",
		Enabled:       true,
		FeeRateBPS:    250,
		FeeFixedCents: 20,
		Values:        map[string]string{"flow": "cashier", "refund_outcome": "succeeded"},
	}
	if err := s.SaveChannel(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	channels, err := model.NewStore(db).Channels(t.Context(), project)
	if err != nil || len(channels) != 1 || channels[0].Mode != "sandbox" {
		t.Fatalf("模拟支付应锁定为 sandbox 模式，实际: %+v err=%v", channels, err)
	}

	// 2. Cashier 模式：发起支付返回站内模拟收银台跳转路径。
	host := seedCashierOrder(t, db, project, 201, "MOCK-201", 2000)
	action, err := s.Initiate(t.Context(), &paymentdto.InitiateReq{
		ProjectID: project, ChannelCode: "mock", OrderID: 201, OrderNo: "MOCK-201", Currency: "USD", AmountMinor: 2000,
	})
	if err != nil || action == nil || action.Type != paymentdto.ActionRedirect || !strings.HasPrefix(action.RedirectURL, "/api/site/payments/mock/") {
		t.Fatalf("cashier 模式发起结果不符合预期: %+v err=%v", action, err)
	}
	parsedURL, err := url.Parse(action.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	ref := parsedURL.Query().Get("ref")
	cashier, err := s.MockCashier(t.Context(), host, project, "mock", ref)
	if err != nil || cashier.OrderNo != "MOCK-201" || cashier.ConfirmSig == "" || cashier.AlreadySettled {
		t.Fatalf("读取模拟收银台失败: %+v err=%v", cashier, err)
	}

	// 3. 挂载 HTTP 路由验证模拟收银台页面渲染、防伪造签名与完整落账链路。
	loader := multi.NewLoader(
		jet.NewOSFileSystemLoader("../../../../pkg/view/ui/templates"),
		jet.NewOSFileSystemLoader("../../../../internal/templates"),
	)
	set := viewjet.NewJetSetFromLoader(loader)
	engine := web.New(nil)
	engine.SetRenderer(viewjet.NewJetHTMLRenderWithSet(set))
	view.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { viewjet.AttachScope(c); c.Next() })
	hosts := map[string]projectcontract.HostBinding{
		"store.test":         host,
		"other-site.test":    {ProjectID: project, SiteID: uuid.NewString()},
		"other-project.test": {ProjectID: uuid.NewString(), SiteID: host.SiteID},
	}
	scope := func(c *web.Ctx) {
		if b, ok := hosts[c.Request().Host]; ok {
			c.Set(builtin.SiteProjectIDKey, b.ProjectID)
			c.Set(builtin.SiteIDKey, b.SiteID)
		}
		c.Next()
	}
	module := paymenthttp.PaymentModule{Service: s, Deps: paymenthttp.PaymentDeps{
		Platform: &platform.Platform{Router: engine}, PublicMiddleware: []web.Middleware{scope},
	}}
	module.Setup()

	getReq := httptest.NewRequest(http.MethodGet, "https://store.test"+action.RedirectURL, nil)
	getRec := httptest.NewRecorder()
	engine.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), "MOCK-201") || !strings.Contains(getRec.Body.String(), cashier.ConfirmSig) {
		t.Fatalf("GET 模拟收银台异常: %d %s", getRec.Code, getRec.Body.String())
	}

	postForm := func(domain string, values url.Values) *httptest.ResponseRecorder {
		values.Set("projectId", project)
		values.Set("channelCode", "mock")
		r := httptest.NewRequest(http.MethodPost, "https://"+domain+"/api/site/payments/mock/complete", strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, r)
		return rec
	}

	for _, domain := range []string{"unknown.test", "other-site.test", "other-project.test"} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://"+domain+action.RedirectURL, nil))
		denied := postForm(domain, url.Values{"ref": {ref}, "outcome": {"paid"}, "confirmSig": {cashier.ConfirmSig}})
		for _, resp := range []*httptest.ResponseRecorder{rec, denied} {
			if resp.Code != http.StatusNotFound || strings.Contains(resp.Body.String(), "MOCK-201") || strings.Contains(resp.Body.String(), cashier.ConfirmSig) {
				t.Fatalf("%s 不应查看或提交其他站点收银台，实际状态 %d", domain, resp.Code)
			}
		}
	}
	if check, err := s.MockCashier(t.Context(), host, project, "mock", ref); err != nil || check.Status != "requires_action" {
		t.Fatalf("拒绝的支付不应落账：%v %v", check, err)
	}
	badRec := postForm("store.test", url.Values{"ref": {ref}, "outcome": {"paid"}, "confirmSig": {"tampered"}})
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("伪造 confirmSig 应返回 401，实际 %d", badRec.Code)
	}

	okRec := postForm("store.test", url.Values{"ref": {ref}, "outcome": {"paid"}, "confirmSig": {cashier.ConfirmSig}})
	if okRec.Code != http.StatusOK || !strings.Contains(okRec.Body.String(), "MOCK-201") || !strings.Contains(okRec.Body.String(), "succeeded") {
		t.Fatalf("模拟支付成功提交异常: %d %s", okRec.Code, okRec.Body.String())
	}

	var orderStatus string
	if err := db.Table("orders").Where("id = ?", 201).Pluck("status", &orderStatus).Error; err != nil || orderStatus != "paid" {
		t.Fatalf("订单应变为 paid，实际 %s err=%v", orderStatus, err)
	}
	var fees []int64
	if err := db.Table("order_fees").Where("order_id = ? AND kind = ?", 201, "payment_fee").Pluck("amount", &fees).Error; err != nil || len(fees) != 1 || fees[0] != 70 {
		t.Fatalf("支付手续费应为 70，实际 %v err=%v", fees, err)
	}

	// 配置损坏时未外发，修复后仅在原退款流水上恢复。
	if err := db.Model(&model.Channel{}).Where("project_id = ?", project).Update("encrypted_secrets", "bad-config").Error; err != nil {
		t.Fatal(err)
	}
	refundReq := &orderdto.RefundOrderReq{OrderID: 201, Original: true, Reason: "mock-refund"}
	if err := ledger.RefundOrder(t.Context(), refundReq); err == nil {
		t.Fatal("配置损坏应阻止退款")
	}
	refundRow := func() model.Transaction {
		var row model.Transaction
		if err := db.Where("project_id = ? AND idempotency_key = ?", project, "refund:order-MOCK-201").Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	failed := refundRow()
	if failed.Status != "failed" || failed.ErrorCode != "runtime_config_error" {
		t.Fatalf("应记录尚未外发的配置错误 %+v", failed)
	}
	if err := db.Model(&model.Channel{}).Where("project_id = ?", project).Update("encrypted_secrets", channels[0].EncryptedSecrets).Error; err != nil {
		t.Fatal(err)
	}

	// 4. 模拟原路退款（succeeded）。
	if err := ledger.RefundOrder(t.Context(), refundReq); err != nil {
		t.Fatalf("模拟原路退款失败: %v", err)
	}
	if err := db.Table("orders").Where("id = ?", 201).Pluck("status", &orderStatus).Error; err != nil || orderStatus != "refunded" {
		t.Fatalf("原路退款后订单应为 refunded，实际 %s err=%v", orderStatus, err)
	}

	if got := refundRow(); got.ID != failed.ID || got.Status != "succeeded" || got.ErrorCode != "" || got.ProviderTradeNo == "" {
		t.Fatalf("同一退款应恢复成功 %+v", got)
	}

	// 5. 切换为 instant 模式 + refund_outcome=failed：下单即支付入账，退款按失败处理。
	req.Values = map[string]string{"flow": "instant", "refund_outcome": "failed"}
	if err := s.SaveChannel(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO orders (id, project_id, order_no, currency, total) VALUES (202, ?, 'MOCK-202', 'USD', 1500)", project).Error; err != nil {
		t.Fatal(err)
	}
	instAction, err := s.Initiate(t.Context(), &paymentdto.InitiateReq{
		ProjectID: project, ChannelCode: "mock", OrderID: 202, OrderNo: "MOCK-202", Currency: "USD", AmountMinor: 1500,
	})
	if err != nil || instAction == nil || instAction.Type != paymentdto.ActionNone {
		t.Fatalf("instant 模式发起应返回 ActionNone: %+v err=%v", instAction, err)
	}
	if err := db.Table("orders").Where("id = ?", 202).Pluck("status", &orderStatus).Error; err != nil || orderStatus != "paid" {
		t.Fatalf("instant 模式订单应直接落账为 paid，实际 %s err=%v", orderStatus, err)
	}
	if err := ledger.RefundOrder(t.Context(), &orderdto.RefundOrderReq{OrderID: 202, Original: true, Reason: "mock-refund-fail"}); err == nil {
		t.Fatal("refund_outcome=failed 时原路退款应返回错误")
	}

	// 6. 关闭模拟支付通道后，模拟收银台立刻不可访问。
	req.Enabled = false
	if err := s.SaveChannel(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MockCashier(t.Context(), host, project, "mock", ref); err == nil {
		t.Fatal("关闭模拟支付后应拒绝访问模拟收银台")
	}
}
