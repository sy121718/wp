package cartservice

import (
	"context"
	"errors"
	"testing"

	cartdto "go_wp/internal/module/cart/dto"
	ordercontract "go_wp/internal/module/order/contract"
)

type stubOrderQuoteErr struct {
	ordercontract.OrderService
	err error
}

func (s *stubOrderQuoteErr) QuoteDiscountRules(_ context.Context, _ *ordercontract.DiscountQuoteReq) (*ordercontract.DiscountQuoteResp, error) {
	return nil, s.err
}

func TestBatch1FillRuleDiscountSetsPayableTotalOnFallback(t *testing.T) {
	res := &cartdto.CartSnapshot{
		Total: 1500,
		Items: []*cartdto.CartItem{{VariantID: "v-1", Quantity: 1}},
	}
	(&Service{}).fillRuleDiscount(t.Context(), "p-1", nil, cartPayload{}, res)
	if res.PayableTotal != 1500 {
		t.Fatalf("orders 为空时 PayableTotal 应等于 Total(1500)，实际 %d", res.PayableTotal)
	}

	res2 := &cartdto.CartSnapshot{
		Total: 2500,
		Items: []*cartdto.CartItem{{VariantID: "v-1", Quantity: 1}},
	}
	(&Service{orders: &stubOrderQuoteErr{err: errors.New("boom")}}).fillRuleDiscount(t.Context(), "p-1", nil, cartPayload{}, res2)
	if res2.PayableTotal != 2500 {
		t.Fatalf("QuoteDiscountRules 报错时 PayableTotal 应等于 Total(2500)，实际 %d", res2.PayableTotal)
	}
}
