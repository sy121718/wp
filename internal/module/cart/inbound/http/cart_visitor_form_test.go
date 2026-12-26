package carthttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	cartdto "go_wp/internal/module/cart/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
)

func TestCheckoutFormReqBinding(t *testing.T) {
	parse := func(body string) *cartdto.CheckoutFormReq {
		body = "projectId=24bd0a2e-1163-46e7-b0e2-1933c6e31279&requestId=33948c6d-7733-49d6-93de-5a44416d389a&" + body
		c := webtest.Context(nil, httptest.NewRecorder())
		c.SetRequest(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r, err := binding.ParseForm[cartdto.CheckoutFormReq](c)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	r := parse("shipName=Alice&billName=Bob&country=US&billCountry=JP&shipPhone=11&billPhone=22")
	req := checkoutFromForm(r)
	if req.Shipping.Name != "Alice" || req.Billing.Name != "Bob" || req.Shipping.Country != "US" || req.Billing.Country != "JP" || req.Shipping.Phone != "11" || req.Billing.Phone != "22" {
		t.Fatalf("收件与账单地址混淆 %+v", req)
	}

}
