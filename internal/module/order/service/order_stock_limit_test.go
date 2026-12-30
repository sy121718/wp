package orderservice

import (
	orderenums "go_wp/internal/module/order/enums"
	productcontract "go_wp/internal/module/product/contract"
	"testing"
	"time"
)

func TestPurchaseLimitRecheckedOnOrder(t *testing.T) {
	n := 1
	line := &productcontract.PurchaseLineQuote{Quantity: 1, Available: &n, Variant: &productcontract.VariantSnapshot{VariantID: "v"}}
	quote := &productcontract.PurchaseQuote{Lines: []*productcontract.PurchaseLineQuote{line}}
	if err := validatePurchaseAvailability(quote); err != nil {
		t.Fatal(err)
	}
	n = 0
	if err := validatePurchaseAvailability(quote); err == nil || err.Error() != orderenums.ErrStockInsufficient {
		t.Fatalf("限额降至0后必须拒绝，得到 %v", err)
	}
	line.State = "needs_adjustment"
	if _, _, err := orderItemsFromQuote(quote, time.Time{}); err != nil {
		t.Fatalf("购物车仍需显示调整状态 %v", err)
	}
	line.Available = nil
	if err := validatePurchaseAvailability(quote); err != nil {
		t.Fatal(err)
	}
}
