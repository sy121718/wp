package purchasehttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	purchasecontract "go_wp/internal/module/purchase/contract"
	purchaseenums "go_wp/internal/module/purchase/enums"
	purchaseservice "go_wp/internal/module/purchase/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type financePaymentCapture struct {
	payment *purchaseservice.PaymentReq
}

func (*financePaymentCapture) GetPurchaseSettings(context.Context, string) (*purchaseservice.PurchaseSettings, error) {
	return &purchaseservice.PurchaseSettings{DefaultCurrency: "EUR"}, nil
}

func (*financePaymentCapture) SourceNameOf(context.Context, string, string) (string, error) {
	return "供应商甲", nil
}

func (*financePaymentCapture) UnpaidBillOptions(context.Context, string, string, string) ([]purchasecontract.UnpaidBill, error) {
	return []purchasecontract.UnpaidBill{{ID: "bill-usd", BillNo: "B-USD", Currency: "USD", UnpaidAmount: 100}}, nil
}

func (f *financePaymentCapture) RecordPayment(_ context.Context, req *purchaseservice.PaymentReq) (string, error) {
	f.payment = req
	if req.BillAppliedAmount == 0 {
		return "", purchaseenums.Err(purchaseenums.ErrPayApplyInvalid)
	}
	return "payment-1", nil
}

func TestPurchasePaymentDrawerPostsBillCurrencyAmount(t *testing.T) {
	svc := &financePaymentCapture{}
	h := &purchaseFinanceHandle{options: svc, pay: svc.RecordPayment}
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	pageview.InstallOnRouter(router)
	router.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	const submit = "/admin/inventory/purchases/payment"
	router.GET(submit+"-form", h.PurchasePaymentForm).Fragment()
	router.POST(submit, h.RecordPayment)
	const bill = "/admin/inventory/purchases/bill-form"
	router.GET(bill, h.PurchaseBillForm).Fragment()
	if err := router.Group(bill).BindViews(); err != nil {
		t.Fatal(err)
	}
	if err := router.Group("/admin/inventory/purchases/payment-form").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, submit+"-form?project=p1&sourceId=s1&billId=bill-usd", nil))
	for _, want := range []string{`name="currency" value="USD"`, `name="billAppliedAmount"`, `USD 100.00`, `method="post" action="` + submit + `"`, `data-write-target="result"`, `data-write-status`} {
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("付款抽屉缺少 %q，状态 %d：%s", want, rec.Code, rec.Body.String())
		}
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, submit+"-form?project=p1&sourceId=s1&billId=gone", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("失效账单不能转为预付 %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, bill+"?project=p1&sourceId=s1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `name="currency" value="EUR"`) {
		t.Fatalf("记账应读取工程默认币种 %d %s", rec.Code, rec.Body.String())
	}
	post := func(amount string) *httptest.ResponseRecorder {
		form := url.Values{"projectId": {"p1"}, "sourceId": {"s1"}, "billId": {"bill-usd"}, "currency": {"CNY"}, "amount": {"240"}, "billAppliedAmount": {amount}}
		req := httptest.NewRequest(http.MethodPost, submit, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rec := post(""); rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("缺核销额应返回局部 422 响应，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if rec := post("30"); rec.Code != http.StatusOK || svc.payment == nil || svc.payment.BillID != "bill-usd" ||
		svc.payment.Currency != "CNY" || svc.payment.Amount != 240 || svc.payment.BillAppliedAmount != 30 {
		t.Fatalf("付款与账单原币核销必须分别透传，状态 %d，付款 %+v", rec.Code, svc.payment)
	}
}
