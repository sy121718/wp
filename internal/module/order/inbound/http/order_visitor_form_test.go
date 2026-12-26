package orderhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
)

func TestReturnFormReqBinding(t *testing.T) {
	parse := func(body string) *orderdto.ReturnFormReq {
		body = "orderId=42&projectId=24bd0a2e-1163-46e7-b0e2-1933c6e31279&requestId=33948c6d-7733-49d6-93de-5a44416d389a&" + body
		c := webtest.Context(nil, httptest.NewRecorder())
		c.SetRequest(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r, err := binding.ParseForm[orderdto.ReturnFormReq](c)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	req, err := returnFromForm(parse("orderItemId=71&quantity=2&orderItemId=83&quantity=3"))
	if err != nil || len(req.Items) != 2 || req.Items[0].OrderItemID != 71 || req.Items[0].Quantity != 2 || req.Items[1].OrderItemID != 83 || req.Items[1].Quantity != 3 {
		t.Fatalf("退货明细未配对 %+v %v", req, err)
	}
	for _, bad := range []string{"orderItemId=71", "orderItemId=bad&quantity=3", "orderItemId=71&quantity=x"} {
		if _, err := returnFromForm(parse(bad)); err == nil {
			t.Fatalf("未拒绝错误明细 %s", bad)
		}
	}

}
