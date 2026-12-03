package feature

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	orderdto "go_wp/internal/module/order/dto"
	paymentcontract "go_wp/internal/module/payment/contract"
	"go_wp/pkg/facing"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"

	"github.com/gin-gonic/gin"
	"go_wp/internal/appcore"
	paymenthttp "go_wp/internal/module/payment/inbound/http"
	"go_wp/pkg/platform"
	"strconv"
	"strings"
	"sync"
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
	engine := gin.New()
	module := paymenthttp.PaymentModule{Service: s, Deps: paymenthttp.PaymentDeps{Core: &appcore.Core{Platform: &platform.Platform{Router: engine}}}}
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

type fixedRefundPort struct {
	calls  atomic.Int32
	status string
}

func (f *fixedRefundPort) Refund(_ context.Context, req *paymentcontract.RefundReq) (*paymentcontract.RefundResp, error) {
	f.calls.Add(1)
	return &paymentcontract.RefundResp{Status: f.status, ProviderRefundNo: "test-refund-1"}, nil
}

func TestOriginalRefundWaitsForConfirmationAndSettlesOnce(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "1359eba1-6d27-4edc-8911-65172f611ab2"
	support.SeedProjectRow(t, db, project, "退款测试")
	orders := orderservice.NewService(orderservice.ServiceDeps{DB: db, Projects: fixedProjectIDs{project}})
	port := &fixedRefundPort{status: "pending"}
	orders.LinkRefund(port)
	if err := db.Exec("INSERT INTO orders (id, project_id, order_no, currency, total, status) VALUES (100, ?, 'PAY-100', 'USD', 10000, 'paid')", project).Error; err != nil {
		t.Fatal(err)
	}
	// 模拟先收到网关待确认，再收到同一个原路操作的明确结果。
	original := &orderdto.RefundOrderReq{OrderID: 100, Original: true, Reason: "test"}
	if status, _ := facing.StatusOf(orders.RefundOrder(t.Context(), original)); status != 409 {
		t.Fatalf("待确认退款应返回冲突，实际 %d", status)
	}
	if status, _ := facing.StatusOf(orders.RefundOrder(t.Context(), &orderdto.RefundOrderReq{OrderID: 100, Reason: "manual"})); status != 409 {
		t.Fatalf("待确认期间应禁止人工退款，实际 %d", status)
	}
	port.status = "succeeded"
	for range 2 {
		if err := orders.RefundOrder(t.Context(), original); err != nil {
			t.Fatal(err)
		}
	}
	if port.calls.Load() != 2 {
		t.Fatalf("退款确认及重放次数 %d", port.calls.Load())
	}
	var got struct{ Status, OriginalRefundRef, TransactionID string }
	if err := db.Table("orders").Where("id = ?", 100).Take(&got).Error; err != nil || got.Status != "refunded" || got.OriginalRefundRef != "" || got.TransactionID != "test-refund-1" {
		t.Fatalf("退款结果 %v, %v", got, err)
	}
}

type fixedProjectIDs []string

func (ids fixedProjectIDs) ListProjectIDs(context.Context) ([]string, error) { return ids, nil }
