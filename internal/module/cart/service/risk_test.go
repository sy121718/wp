package cartservice

import (
	"errors"
	"testing"

	cartdto "go_wp/internal/module/cart/dto"
	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/risk"
)

func TestRiskCheckoutBeforeQuoteAndOrder(t *testing.T) {
	codec := cookieCodec{secret: []byte("secret-key")}
	cookie, err := codec.encode(cartPayload{I: []cartPayloadLine{{VariantID: "v-1", Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{codec: codec}
	denied := errors.New("拒绝")
	uid := uint64(42)
	ctx := risk.WithCheck(WithSiteScope(t.Context(), "shop", "shop.test"), func(action risk.Action, sub risk.Subject) error {
		if action != risk.Checkout || sub != (risk.Subject{Project: "p", Site: "shop", Session: "guest", Account: "42"}) {
			t.Fatal("结账主体错误")
		}
		return denied
	})
	result, err := svc.Checkout(ctx, &cartdto.CartCheckoutReq{ProjectID: "p", UserID: &uid, AcquisitionActorKey: "guest", Cookie: cookie, Email: "a@b.com", Name: "张三", Phone: "13800138000", CouponCode: "SAVE10", Shipping: ordercontract.OrderAddress{Address: "测试地址"}})
	if result != nil || err != denied {
		t.Fatalf("未在报价和建单前拒绝，得到 %v", err)
	}
}
