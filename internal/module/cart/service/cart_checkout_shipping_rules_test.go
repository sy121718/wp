package cartservice

import (
	"context"
	"errors"
	"testing"

	cartdto "go_wp/internal/module/cart/dto"
	ordercontract "go_wp/internal/module/order/contract"
	productcontract "go_wp/internal/module/product/contract"
)

type checkoutShippingOrder struct {
	stubOrderQuote
	quoteErr error
}

func (s *checkoutShippingOrder) QuoteCheckout(_ context.Context, req *ordercontract.CreateOrderReq) (*ordercontract.CheckoutQuote, error) {
	s.lastQuoteReq = &ordercontract.DiscountQuoteReq{ProjectID: req.ProjectID, Shipping: req.Shipping, Items: req.Items}
	if s.quoteErr != nil {
		return nil, s.quoteErr
	}
	fee := int64(0)
	if req.Shipping.Country == "CN" {
		fee = 800
	}
	return &ordercontract.CheckoutQuote{ShippingTotal: fee}, nil
}

func TestCheckoutShippingThresholdUsesAddressScopedPromotion(t *testing.T) {
	for _, country := range []string{"CN", "US"} {
		t.Run(country, func(t *testing.T) {
			orders := &checkoutShippingOrder{}
			svc, req := checkoutShippingFixture(t, orders)
			req.Shipping.Country = country
			if _, err := svc.Checkout(t.Context(), req); err != nil {
				t.Fatal(err)
			}
			if orders.lastQuoteReq == nil || orders.lastQuoteReq.Shipping != orders.createdOrder.Shipping {
				t.Fatalf("报价必须使用建单的同一收货地址: quote=%+v created=%+v", orders.lastQuoteReq, orders.createdOrder)
			}
			want := int64(0)
			if country == "CN" {
				want = 800
			}
			if orders.createdOrder.ExpectedCheckout.ShippingTotal != want {
				t.Fatalf("%s 运费=%d，期望=%d", country, orders.createdOrder.ExpectedCheckout.ShippingTotal, want)
			}
		})
	}
}

func TestCheckoutPromotionReadFailureDoesNotCreateOrder(t *testing.T) {
	failure := errors.New("区域促销读取失败")
	orders := &checkoutShippingOrder{quoteErr: failure}
	svc, req := checkoutShippingFixture(t, orders)
	if got, err := svc.Checkout(t.Context(), req); got != nil || !errors.Is(err, failure) {
		t.Fatalf("应返回报价错误: got=%+v err=%v", got, err)
	}
	if orders.createdOrder != nil {
		t.Fatal("促销读取失败不得按未命中继续建单")
	}
}

func checkoutShippingFixture(t *testing.T, orders ordercontract.OrderService) (*Service, *cartdto.CartCheckoutReq) {
	t.Helper()
	codec := cookieCodec{secret: []byte("shipping-rules-test")}
	cookie, err := codec.encode(cartPayload{V: cartCookieVersion, I: []cartPayloadLine{{VariantID: "v-1", Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	return &Service{
		codec: codec, orders: orders,
		product: &stubShippingProduct{snaps: []*productcontract.VariantSnapshot{{VariantID: "v-1", ProjectID: "p-1", Price: 12000, Enabled: true, Published: true}}},
	}, &cartdto.CartCheckoutReq{
		ProjectID: "p-1", Cookie: cookie, Email: "buyer@example.com", Name: "买家", Phone: "13800138000", RequestID: "shipping-1",
		Shipping: ordercontract.OrderAddress{Address: "测试地址", Country: "CN", Province: "GD"},
	}
}
