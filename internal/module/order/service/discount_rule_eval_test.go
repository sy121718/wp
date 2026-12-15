package orderservice

import (
	"testing"
	"time"

	json "go_wp/pkg/jsonx"
	ordermodel "go_wp/internal/module/order/model"
)

func TestEvaluateDiscountRulesBasic(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	ctx := &DiscountContext{
		Now: now, Subtotal: 20000, LoggedIn: true, OrderCount: 0, TotalSpent: 0,
		Items: []DiscountItem{
			{ProductID: "p1", SKU: "A", CategoryIDs: []string{"c1"}, Quantity: 1, UnitPrice: 10000, LineTotal: 10000},
			{ProductID: "p2", SKU: "B", Quantity: 2, UnitPrice: 5000, LineTotal: 10000},
		},
	}
	rules := []*ordermodel.DiscountRuleEntity{
		{ID: "r1", Name: "首单 10%", Status: 1, Priority: 1, Stackable: true,
			Conditions: []*ordermodel.DiscountConditionEntity{{Kind: "first_order", Values: json.RawMessage(`["1"]`)}},
			Actions:    []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 10}}},
		{ID: "r2", Name: "指定商品减 50", Status: 1, Priority: 2, Stackable: true,
			Conditions: []*ordermodel.DiscountConditionEntity{{Kind: "products", Values: json.RawMessage(`["p1"]`)}},
			Actions:    []*ordermodel.DiscountActionEntity{{Kind: "fixed", Value: 500}}},
		{ID: "r3", Name: "关闭的规则", Status: 0, Priority: 3, Stackable: true,
			Actions: []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 50}}},
		{ID: "r4", Name: "非首单不命中", Status: 1, Priority: 4,
			Conditions: []*ordermodel.DiscountConditionEntity{{Kind: "first_order", Values: json.RawMessage(`["0"]`)}},
			Actions:    []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 50}}},
	}
	got := EvaluateDiscountRules(rules, ctx)
	if len(got) != 2 {
		t.Fatalf("got %d discounts, want 2: %+v", len(got), got)
	}
	if got[0].RuleID != "r1" || got[0].Amount != 2000 {
		t.Fatalf("r1 = %+v, want amount 2000", got[0])
	}
	if got[1].RuleID != "r2" || got[1].Amount != 500 {
		t.Fatalf("r2 = %+v, want amount 500", got[1])
	}
	if got[1].ItemDiscounts[0] != 500 || got[1].ItemDiscounts[1] != 0 {
		t.Fatalf("r2 item discounts = %+v, want only item0 500", got[1].ItemDiscounts)
	}
}

func TestEvaluateDiscountRulesStackable(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	ctx := &DiscountContext{Now: now, Subtotal: 10000, Items: []DiscountItem{{ProductID: "p1", Quantity: 1, UnitPrice: 10000, LineTotal: 10000}}}
	rules := []*ordermodel.DiscountRuleEntity{
		{ID: "r1", Status: 1, Priority: 1, Stackable: false,
			Actions: []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 10}}},
		{ID: "r2", Status: 1, Priority: 2,
			Actions: []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 20}}},
	}
	got := EvaluateDiscountRules(rules, ctx)
	if len(got) != 1 || got[0].RuleID != "r1" {
		t.Fatalf("stackable=false should stop: %+v", got)
	}
}

func TestEvaluateDiscountRulesConditions(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 30, 0, 0, time.UTC) // 周日
	base := func() *DiscountContext {
		return &DiscountContext{
			Now: now, Subtotal: 5000, LoggedIn: false,
			ShippingCountry: "CN", ShippingProvince: "GD", PaymentMethod: "wechat",
			Items: []DiscountItem{{ProductID: "p1", SKU: "SKU-1", CategoryIDs: []string{"c1"}, Quantity: 2, UnitPrice: 2500, LineTotal: 5000}},
		}
	}
	rule := func(kind string, vals string) []*ordermodel.DiscountRuleEntity {
		return []*ordermodel.DiscountRuleEntity{{
			ID: "r", Status: 1, Priority: 1, Stackable: true,
			Conditions: []*ordermodel.DiscountConditionEntity{{Kind: kind, Values: json.RawMessage(vals)}},
			Actions:    []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 10}},
		}}
	}
	cases := []struct {
		name string
		kind string
		vals string
		want bool
	}{
		{"分类命中", "categories", `["c1"]`, true},
		{"SKU 不命中", "skus", `["SKU-2"]`, false},
		{"最低小计命中", "min_subtotal", `["5000"]`, true},
		{"最低件数不足", "min_items", `["3"]`, false},
		{"未登录条件不成立", "logged_in", `["1"]`, false},
		{"支付方式命中", "payment_method", `["wechat"]`, true},
		{"国家命中", "shipping_country", `["CN"]`, true},
		{"星期命中（周日=7）", "weekday", `["7"]`, true},
		{"时间段内", "time_range", `["09:00","18:00"]`, true},
		{"日期区间外", "date_range", `["2026-01-01","2026-01-31"]`, false},
		{"未知 kind 不成立", "whatever", `["1"]`, false},
	}
	for _, tc := range cases {
		got := len(EvaluateDiscountRules(rule(tc.kind, tc.vals), base())) == 1
		if got != tc.want {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
