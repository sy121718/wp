package feature

import (
	"testing"

	orderdto "go_wp/internal/module/order/dto"
)

func TestShippingRegionDiscountQuoteEqualsOrder(t *testing.T) {
	f := newOrderFixture(t)
	if f == nil {
		return
	}
	ctx := t.Context()
	_, vid := f.addProduct(t, "区域促销商品", 120, 10)
	if err := f.orders.SaveDiscountRule(ctx, &orderdto.DiscountRuleResp{
		ProjectID: f.projectID, Name: "指定国家省份优惠", Status: 1, Priority: 1,
		Conditions: []orderdto.DiscountRuleConditionReq{{Kind: "shipping_country", Values: []string{"CN"}}, {Kind: "shipping_province", Values: []string{"GD"}}},
		Actions:    []orderdto.DiscountRuleActionReq{{Kind: "fixed", Value: 5000}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, country := range []string{"CN", "US"} {
		t.Run(country, func(t *testing.T) {
			req := f.createBaseReq(vid, 1)
			req.Shipping.Country, req.Shipping.Province = country, "GD"
			quote, err := f.orders.QuoteDiscountRules(ctx, &orderdto.DiscountQuoteReq{ProjectID: f.projectID, Items: req.Items, Shipping: req.Shipping, CustomerEmail: req.CustomerEmail})
			if err != nil {
				t.Fatal(err)
			}
			want := int64(0)
			if country == "CN" {
				want = 5000
			}
			if quote.Amount != want {
				t.Fatalf("%s 报价折扣=%d，期望=%d", country, quote.Amount, want)
			}
			created, err := f.orders.CreateOrder(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			persisted, err := f.orders.GetOrder(ctx, &orderdto.GetOrderReq{ProjectID: f.projectID, OrderID: created.ID})
			if err != nil {
				t.Fatal(err)
			}
			if created.Total != 12000-quote.Amount || persisted.Head.DiscountAmount != quote.Amount {
				t.Fatalf("报价与落单不一致: quote=%+v created=%+v persisted=%+v", quote, created, persisted.Head)
			}
		})
	}
}
