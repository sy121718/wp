package orderservice

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
)

func bindFulfilmentInput[T any](t *testing.T, values url.Values) *T {
	t.Helper()
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(values.Encode())))
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req, err := binding.Form[T](c)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestDispatchPackageLinesPreserveOrder(t *testing.T) {
	input := bindFulfilmentInput[orderdto.DispatchPackagesForm](t, url.Values{
		"orderId": {"101"}, "lineItemId": {"33", "11", "22", "44", "55", "66", "77"},
		"lineQuantity": {"1", "3", "2", "", "4", "5"},
		"linePackage":  {"3", "1", "3", "2", ""},
	})
	got, err := packagePlan(input)
	want := []orderdto.PackagePlanReq{
		{PackageNo: 3, Lines: []orderdto.PackagePlanLine{{OrderItemID: 33, Quantity: 1}, {OrderItemID: 22, Quantity: 2}}},
		{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: 11, Quantity: 3}, {OrderItemID: 55, Quantity: 4}, {OrderItemID: 66, Quantity: 5}}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("包裹或明细顺序错误 %+v %v", got, err)
	}
}

func TestReplaceItemVouchersKeepSubmittedOrder(t *testing.T) {
	input := bindFulfilmentInput[orderdto.ReplaceItemForm](t, url.Values{
		"orderId": {"101"}, "orderItemId": {"22"}, "newSkuCode": {"sku-2"}, "reason": {"换货"},
		"attachmentIds": {"1, 2, 0, bad", "3", "9223372036854775807"},
	})
	ids, err := replacementVouchers(input.VoucherIDs)
	if err != nil || !reflect.DeepEqual(ids, []int64{1, 2, 3, math.MaxInt64}) {
		t.Fatalf("凭证解析异常 %v %v", ids, err)
	}
}

func TestFulfilmentRejectsOverflowBeforeWrite(t *testing.T) {
	svc := &Service{}
	for _, num := range []string{"9223372036854775808", "18446744073709551617", strings.Repeat("9", 80)} {
		for _, field := range []string{"lineItemId", "lineQuantity", "linePackage"} {
			values := url.Values{"orderId": {"1"}, "lineItemId": {"1"}, "linePackage": {"1"}, "lineQuantity": {"1"}}
			values.Set(field, num)
			form := bindFulfilmentInput[orderdto.DispatchPackagesForm](t, values)
			if err := svc.DispatchPackageLines(context.Background(), form, 1, "op"); err == nil {
				t.Fatalf("未拒绝 %s 溢出 %s", field, num)
			}
		}
		form := &orderdto.ReplaceItemForm{OrderID: 1, OrderItemID: 2, Reason: "换货", VoucherIDs: []string{"5," + num}}
		if err := svc.ReplaceOrderItem(context.Background(), form, 1, "op"); err == nil {
			t.Fatalf("未拒绝凭据溢出 %s", num)
		}
	}
}
