package feature

import (
	"testing"

	orderdto "go_wp/internal/module/order/dto"
)

func TestBogoQuoteEqualsPersistedOrderAcrossProducts(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	_, cheap := f.addProduct(t, "买赠低价商品", 1, 10)
	_, expensive := f.addProduct(t, "买赠高价商品", 2, 10)
	if err := f.orders.SaveDiscountRule(ctx, &orderdto.DiscountRuleResp{
		ProjectID: f.projectID, Name: "跨商品买一赠二", Status: 1, Priority: 1,
		Actions: []orderdto.DiscountRuleActionReq{{Kind: "bogo", BuyQty: 1, GetQty: 2, GetPct: 100}},
	}); err != nil {
		t.Fatal(err)
	}
	req := f.createBaseReq(cheap, 1)
	req.Items = append(req.Items, orderdto.OrderItemReq{VariantID: expensive, Quantity: 2})
	quote, err := f.orders.QuoteDiscountRules(ctx, &orderdto.DiscountQuoteReq{
		ProjectID: f.projectID, CustomerEmail: req.CustomerEmail, Items: req.Items,
	})
	if err != nil {
		t.Fatal(err)
	}
	if quote.Amount != 300 {
		t.Fatalf("应赠送 1 件 100 分和 1 件 200 分商品，报价=%+v", quote)
	}
	created, err := f.orders.CreateOrder(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.ID})
	if err != nil {
		t.Fatal(err)
	}
	if created.Total != 500-quote.Amount || detail.Head.Total != created.Total || detail.Head.DiscountAmount != quote.Amount {
		t.Fatalf("报价/建单/落库不一致: quote=%+v created=%+v head=%+v", quote, created, detail.Head)
	}
	discounts, err := f.orders.OrderDiscountDetails(ctx, f.projectID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(discounts) != 1 || discounts[0].Kind != "bogo" || discounts[0].Amount != quote.Amount {
		t.Fatalf("持久化规则明细与报价不一致: %+v", discounts)
	}
	var linesTotal, linesDiscount int64
	for _, line := range detail.Items {
		linesTotal += line.LineTotal
		linesDiscount += line.LineDiscount
	}
	if linesTotal != created.Total || linesDiscount != quote.Amount {
		t.Fatalf("订单行与订单头金额不守恒: total=%d discount=%d", linesTotal, linesDiscount)
	}
	if f.reservedOf(t, cheap) != 1 || f.reservedOf(t, expensive) != 2 {
		t.Fatal("赠品仍须按实际下单数量预占库存")
	}
}
