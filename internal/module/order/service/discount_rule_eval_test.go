package orderservice

import (
	"math/big"
	"testing"
	"time"

	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	json "go_wp/pkg/jsonx"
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

func TestEvaluateDiscountRulesFXAndStackingAndBogoCap(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	// BUG-213: 主币 -> 订单币 换算率 7/1（例如 1 USD = 7 CNY）。
	fxCtx := &DiscountContext{
		Now: now, Subtotal: 70000, ToOrderRate: big.NewRat(7, 1),
		Items: []DiscountItem{{ProductID: "p1", Quantity: 2, UnitPrice: 35000, LineTotal: 70000}},
	}
	fxRules := []*ordermodel.DiscountRuleEntity{
		{
			ID: "fx-fixed", Status: 1, Priority: 1, Stackable: true,
			Conditions: []*ordermodel.DiscountConditionEntity{{Kind: "min_subtotal", Values: json.RawMessage(`["10000"]`)}},
			Actions:    []*ordermodel.DiscountActionEntity{{Kind: "fixed", Value: 1000}},
		},
		{
			ID: "fx-set", Status: 1, Priority: 2, Stackable: true,
			Actions: []*ordermodel.DiscountActionEntity{{Kind: "set_price", Value: 4000}},
		},
	}
	gotFX := EvaluateDiscountRules(fxRules, fxCtx)
	if len(gotFX) != 2 || gotFX[0].Amount != 7000 || gotFX[1].Amount != 14000 {
		t.Fatalf("跨币种折扣换算错误: got=%+v, want fixed=7000 set_price=14000", gotFX)
	}

	// BUG-443: 多条 stackable percent 应折上折（10000 -> -6000 剩 4000 -> -2400 剩 1600）。
	stackCtx := &DiscountContext{
		Now: now, Subtotal: 10000,
		Items: []DiscountItem{{ProductID: "p1", Quantity: 1, UnitPrice: 10000, LineTotal: 10000}},
	}
	stackRules := []*ordermodel.DiscountRuleEntity{
		{ID: "s1", Status: 1, Priority: 1, Stackable: true, Actions: []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 60}}},
		{ID: "s2", Status: 1, Priority: 2, Stackable: true, Actions: []*ordermodel.DiscountActionEntity{{Kind: "percent", Value: 60}}},
	}
	gotStack := EvaluateDiscountRules(stackRules, stackCtx)
	if len(gotStack) != 2 || gotStack[0].Amount != 6000 || gotStack[1].Amount != 2400 {
		t.Fatalf("stackable percent 应按折上折计算: got=%+v, want 6000 & 2400", gotStack)
	}

	// BUG-443: bogo get_percent > 100 评估时封顶 100%，且保存校验拒绝。
	bogoCtx := &DiscountContext{
		Now: now, Subtotal: 2000,
		Items: []DiscountItem{{ProductID: "p1", Quantity: 2, UnitPrice: 1000, LineTotal: 2000}},
	}
	bogoRules := []*ordermodel.DiscountRuleEntity{
		{ID: "b1", Status: 1, Priority: 1, Stackable: true, Actions: []*ordermodel.DiscountActionEntity{{Kind: "bogo", Params: json.RawMessage(`{"buy_qty":1,"get_qty":1,"get_percent":150}`)}}},
	}
	gotBogo := EvaluateDiscountRules(bogoRules, bogoCtx)
	if len(gotBogo) != 1 || gotBogo[0].Amount != 1000 {
		t.Fatalf("bogo get_percent 超 100 应封顶 100%%: got=%+v", gotBogo)
	}
	var s Service
	err := s.SaveDiscountRule(t.Context(), &orderdto.DiscountRuleResp{
		ProjectID: "p1", Name: "bad-bogo", Status: 1, Priority: 1,
		Actions: []orderdto.DiscountRuleActionReq{{Kind: "bogo", BuyQty: 1, GetQty: 1, GetPct: 120}},
	})
	if err == nil {
		t.Fatal("SaveDiscountRule 应拒绝 get_percent > 100")
	}
}
