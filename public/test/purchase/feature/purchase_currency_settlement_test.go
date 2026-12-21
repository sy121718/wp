package feature

import (
	"context"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	fxcontract "go_wp/internal/module/fx/contract"
	fxservice "go_wp/internal/module/fx/service"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchasemodel "go_wp/internal/module/purchase/model"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/pkg/facing"
)

func TestPurchaseCrossCurrencyAppliesBillAmount(t *testing.T) {
	f := newPurchaseFixture(t)
	ctx := t.Context()
	source := mustSourceID(t, f)
	fx := fxservice.NewService(fxservice.Deps{DB: f.db, Projects: f.projects})
	if _, err := fx.AddManualRate(ctx, &fxcontract.AddManualRateReq{
		ProjectID: f.projectID, Base: "USD", Quote: "CNY", Rate: "7",
		EffectiveAt: time.Now().UTC().Add(-time.Minute).Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	bill, err := f.purchase.RecordBill(ctx, &purchaseservice.BillReq{
		ProjectID: f.projectID, SourceID: source, Amount: 100, Currency: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}
	payment := purchaseservice.PaymentReq{
		ProjectID: f.projectID, SourceID: source, BillID: bill, Currency: "CNY", Amount: 240,
	}
	for _, tc := range []struct {
		name   string
		change func(*purchaseservice.PaymentReq)
		status int
	}{
		{"未填核销额", func(*purchaseservice.PaymentReq) {}, http.StatusUnprocessableEntity},
		{"负数核销", func(r *purchaseservice.PaymentReq) { r.BillAppliedAmount = -30 }, http.StatusUnprocessableEntity},
		{"超出精度", func(r *purchaseservice.PaymentReq) { r.BillAppliedAmount = 30.001 }, http.StatusUnprocessableEntity},
		{"非有限核销额", func(r *purchaseservice.PaymentReq) { r.BillAppliedAmount = math.NaN() }, http.StatusUnprocessableEntity},
		{"供应商不匹配", func(r *purchaseservice.PaymentReq) { r.SourceID = uuid.NewString() }, http.StatusNotFound},
		{"预付不核销", func(r *purchaseservice.PaymentReq) { r.BillID, r.BillAppliedAmount = "", 30 }, http.StatusUnprocessableEntity},
		{"同币种不另填核销额", func(r *purchaseservice.PaymentReq) { r.Currency, r.BillAppliedAmount = "USD", 30 }, http.StatusUnprocessableEntity},
		{"超额核销", func(r *purchaseservice.PaymentReq) { r.BillAppliedAmount = 100.01 }, http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := payment
			tc.change(&in)
			id, err := f.purchase.RecordPayment(ctx, &in)
			status, _ := facing.StatusOf(err)
			if id != "" || status != tc.status {
				t.Fatalf("应拒绝写入 (status=%d)，实际 id=%q err=%v", tc.status, id, err)
			}
		})
	}
	payment.BillAppliedAmount = 30
	checkPayment := func(in purchaseservice.PaymentReq, wantFX float64) purchasemodel.PaymentEntity {
		t.Helper()
		id, err := f.purchase.RecordPayment(ctx, &in)
		if err != nil {
			t.Fatal(err)
		}
		var got purchasemodel.PaymentEntity
		if err := f.db.Where("id = ?", id).Take(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got.BillAppliedAmount == nil || *got.BillAppliedAmount != in.BillAppliedAmount || got.BaseAmount != in.Amount || got.FXDiffBase != wantFX {
			t.Fatalf("实付、账单原币核销和汇兑差不符：%+v", got)
		}
		return got
	}
	checkBalance := func(unpaid, base float64) {
		t.Helper()
		options, err := f.purchase.UnpaidBillOptions(ctx, f.projectID, source, "")
		if err != nil || (unpaid == 0 && len(options) != 0) ||
			(unpaid > 0 && (len(options) != 1 || options[0].Currency != "USD" || options[0].UnpaidAmount != unpaid)) {
			t.Fatalf("未结原币应为 USD %.2f，实际 %+v，错误 %v", unpaid, options, err)
		}
		aging, err := f.purchase.PayableAging(ctx, f.projectID)
		if err != nil || aging.Total != base {
			t.Fatalf("未结账面金额应为 CNY %.2f，实际 %+v，错误 %v", base, aging, err)
		}
	}
	first := checkPayment(payment, 30)
	checkBalance(70, 490)
	payment.Amount, payment.BillAppliedAmount = 550, 70
	checkPayment(payment, 60)
	checkBalance(0, 0)

	// 现有冲销账目通过反向流水表达；这里用隔离库的真实行验证汇总符号，不新增冲销端点。
	reversal := first
	reversal.ID, reversal.PaymentNo = uuid.NewString(), "REVERSE-"+first.PaymentNo
	reversal.ReversalOf, reversal.IsReversal, reversal.FXDiffBase = &first.ID, true, -first.FXDiffBase
	if err := f.db.Create(&reversal).Error; err != nil {
		t.Fatal(err)
	}
	checkBalance(30, 210)

	// 旧跨币种行没有原币核销记录：CNY 70 仍按原冻结口径抵 USD 10，不用旧差额反推。
	legacy := first
	legacy.ID, legacy.PaymentNo = uuid.NewString(), "LEGACY-"+first.PaymentNo
	legacy.Amount, legacy.BaseAmount, legacy.FXDiffBase, legacy.BillAppliedAmount = 70, 70, -630, nil
	if err := f.db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	checkBalance(20, 140)
	var rows int64
	if err := f.db.Model(&purchasemodel.PaymentEntity{}).Count(&rows).Error; err != nil || rows != 4 {
		t.Fatalf("应只有两笔有效付款、一笔冲销及一期历史夹具，实际 %d，错误 %v", rows, err)
	}
}

func TestPurchaseResettlementKeepsRoundedBookPrincipal(t *testing.T) {
	f := newPurchaseFixture(t)
	ctx := t.Context()
	source := mustSourceID(t, f)
	fx := fxservice.NewService(fxservice.Deps{DB: f.db, Projects: f.projects})
	if _, err := fx.AddManualRate(ctx, &fxcontract.AddManualRateReq{
		ProjectID: f.projectID, Base: "USD", Quote: "CNY", Rate: "0.00666667",
		EffectiveAt: time.Now().UTC().Add(-time.Minute).Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	bill, err := f.purchase.RecordBill(ctx, &purchaseservice.BillReq{
		ProjectID: f.projectID, SourceID: source, Amount: 3, Currency: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}
	pay := func(wantFX float64) purchasemodel.PaymentEntity {
		t.Helper()
		id, err := f.purchase.RecordPayment(ctx, &purchaseservice.PaymentReq{
			ProjectID: f.projectID, SourceID: source, BillID: bill, Currency: "CNY", Amount: 0.01, BillAppliedAmount: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		var got purchasemodel.PaymentEntity
		if err := f.db.Where("id = ?", id).Take(&got).Error; err != nil || got.FXDiffBase != wantFX {
			t.Fatalf("分位差额应为 %.2f，实际 %.2f，错误 %v", wantFX, got.FXDiffBase, err)
		}
		return got
	}
	pay(0)
	middle := pay(0.01)
	pay(0)
	reversal := middle
	reversal.ID, reversal.PaymentNo = uuid.NewString(), "REVERSE-"+middle.PaymentNo
	reversal.ReversalOf, reversal.IsReversal, reversal.FXDiffBase = &middle.ID, true, -middle.FXDiffBase
	if err := f.db.Create(&reversal).Error; err != nil {
		t.Fatal(err)
	}
	pay(0.01) // 原币仍缺 1，但只冲掉零账面本金：剩余两笔已入账完整的 CNY 0.02。
	options, err := f.purchase.UnpaidBillOptions(ctx, f.projectID, source, "")
	if err != nil || len(options) != 0 {
		t.Fatalf("重新核销后应结清，实际 %+v，错误 %v", options, err)
	}
}

func TestPurchaseConcurrentPaymentsCannotOverapply(t *testing.T) {
	f := newPurchaseFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	source := mustSourceID(t, f)
	bill, err := f.purchase.RecordBill(ctx, &purchaseservice.BillReq{
		ProjectID: f.projectID, SourceID: source, Currency: "CNY", Amount: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	start, results := make(chan struct{}), make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := f.purchase.RecordPayment(ctx, &purchaseservice.PaymentReq{
				ProjectID: f.projectID, SourceID: source, BillID: bill, Currency: "CNY", Amount: 60,
			})
			results <- err
		}()
	}
	close(start)
	successes, conflicts := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if fact, ok := facing.FactOf(err); ok && fact.Key == purchaseenums.ErrPayApplyOver {
			conflicts++
		} else {
			t.Errorf("非预期写入错误：%v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("两笔并发应一成一拒，实际成功 %d，冲突 %d", successes, conflicts)
	}
	options, err := f.purchase.UnpaidBillOptions(ctx, f.projectID, source, "")
	if err != nil || len(options) != 1 || options[0].UnpaidAmount != 40 {
		t.Fatalf("并发后应余 CNY 40，实际 %+v，错误 %v", options, err)
	}
}
