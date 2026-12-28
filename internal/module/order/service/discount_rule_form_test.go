package orderservice

import (
	"context"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils/money"
)

func TestParseYuanToCentsAndFormat(t *testing.T) {
	cases := []struct {
		raw      string
		want     int64
		ok       bool
		wantText string
	}{
		{raw: "100", want: 10000, ok: true, wantText: "100"},
		{raw: "19.5", want: 1950, ok: true, wantText: "19.5"},
		{raw: "19.99", want: 1999, ok: true, wantText: "19.99"},
		{raw: "92233720368547758.07", want: 9223372036854775807, ok: true, wantText: "92233720368547758.07"},
		{raw: "92233720368547758.08", ok: false},
		{raw: "184467440737095517", ok: false},
		{raw: "0.05", want: 5, ok: true, wantText: "0.05"},
		{raw: " 0 ", want: 0, ok: true, wantText: "0"},
		{raw: "0.00", want: 0, ok: true, wantText: "0"},
		{raw: "", ok: false},
		{raw: "-5", ok: false},
		{raw: "12.345", ok: false},
		{raw: "12.", ok: false},
		{raw: "1.+5", ok: false},
		{raw: ".5", ok: false},
		{raw: "abc", ok: false},
	}

	for _, tc := range cases {
		got, ok := money.ParseYuanToCents(tc.raw)
		if ok != tc.ok {
			t.Fatalf("money.ParseYuanToCents(%q) ok=%v, want %v", tc.raw, ok, tc.ok)
		}
		if !tc.ok {
			continue
		}
		if got != tc.want {
			t.Fatalf("money.ParseYuanToCents(%q) = %d, want %d", tc.raw, got, tc.want)
		}
		if text := money.CentsToYuanText(got); text != tc.wantText {
			t.Fatalf("money.CentsToYuanText(%d) = %q, want %q", got, text, tc.wantText)
		}
	}
}

func TestParseDiscountFormConditionsAndActionsMoneyConversion(t *testing.T) {
	conds, err := parseDiscountFormConditions(
		[]string{"min_subtotal", "products"},
		[]string{"199.5", "p1, p2"},
	)
	if err != nil {
		t.Fatalf("parseDiscountFormConditions failed: %v", err)
	}
	if len(conds) != 2 {
		t.Fatalf("conds len = %d, want 2", len(conds))
	}
	if len(conds[0].Values) != 1 || conds[0].Values[0] != "19950" {
		t.Fatalf("min_subtotal values = %v, want [19950]", conds[0].Values)
	}
	if len(conds[1].Values) != 2 || conds[1].Values[0] != "p1" || conds[1].Values[1] != "p2" {
		t.Fatalf("products values = %v, want [p1 p2]", conds[1].Values)
	}

	if _, err := parseDiscountFormConditions([]string{"min_spent"}, []string{"bad"}); err == nil {
		t.Fatal("expected error for invalid yuan in min_spent")
	}

	acts, err := parseDiscountFormActions(
		[]string{"fixed", "percent", "free_shipping"},
		[]string{"25.5", "15", ""},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatalf("parseDiscountFormActions failed: %v", err)
	}
	if len(acts) != 3 {
		t.Fatalf("acts len = %d, want 3", len(acts))
	}
	if acts[0].Value != 2550 {
		t.Fatalf("fixed value = %d, want 2550", acts[0].Value)
	}
	if acts[1].Value != 15 {
		t.Fatalf("percent value = %d, want 15", acts[1].Value)
	}
	if acts[2].Value != 0 {
		t.Fatalf("free_shipping value = %d, want 0", acts[2].Value)
	}

	if _, err := parseDiscountFormActions([]string{"set_price"}, []string{"-1"}, nil, nil, nil); err == nil {
		t.Fatal("expected error for negative yuan in set_price")
	}
}

func TestDiscountConditionAmount(t *testing.T) {
	if discountConditionAmount("skus", []string{"1"}) != nil {
		t.Fatal("普通条件不应解析为金额")
	}
	for _, kind := range []string{"min_spent", "min_subtotal"} {
		for _, tc := range []struct {
			values []string
			want   int64
			valid  bool
		}{
			{[]string{"0"}, 0, true}, {[]string{"1"}, 1, true}, {[]string{"1999"}, 1999, true},
			{[]string{"9007199254740993"}, 9007199254740993, true},
			{[]string{"9223372036854775807"}, 9223372036854775807, true},
			{[]string{"9223372036854775808"}, 0, false},
			{[]string{"abc"}, 0, false}, {[]string{"-1"}, 0, false}, {nil, 0, false}, {[]string{"1", "2"}, 0, false},
		} {
			got := discountConditionAmount(kind, tc.values)
			if got == nil || got.Valid != tc.valid || got.Cents != tc.want {
				t.Errorf("%s %q 金额错误，得到 %+v", kind, tc.values, got)
			}
		}
		if _, err := parseDiscountFormConditions([]string{kind}, []string{"92233720368547758.08"}); err == nil {
			t.Errorf("%s 应拒绝溢出金额", kind)
		}
	}
}

func TestSaveDiscountRuleRejectsInvalidThreshold(t *testing.T) {
	for _, kind := range []string{"min_subtotal", "min_spent"} {
		for _, values := range [][]string{nil, {"abc"}, {"9223372036854775808"}} {
			err := (&Service{}).SaveDiscountRule(t.Context(), &orderdto.DiscountRuleResp{
				ProjectID: "p-1", Name: "门槛校验", Priority: 1,
				Conditions: []orderdto.DiscountRuleConditionReq{{
					Kind: kind, Values: values,
					Amount: &orderdto.DiscountConditionAmount{Valid: true},
				}},
				Actions: []orderdto.DiscountRuleActionReq{{Kind: "percent", Value: 10}},
			})
			if err == nil {
				t.Errorf("%s 写入应拒绝 %q", kind, values)
			}
		}
	}
}

func TestDiscountActionFields(t *testing.T) {
	for _, tc := range []struct{ kind, value, buy, get, pct string }{
		{"bogo", "", "1x", "2", ""}, {"bogo", "", "1", "9223372036854775808", ""}, {"bogo", "", "1", "2", "1x"}, {"bogo", "", "1", "2", "0"}, {"bogo", "", "1", "2", "101"},
		{"percent", "0", "", "", ""}, {"cheapest", "0", "", "", ""}, {"cheapest", "101", "", "", ""}, {"unknown", "1", "", "", ""},
	} {
		if _, err := parseDiscountFormActions([]string{tc.kind}, []string{tc.value}, []string{tc.buy}, []string{tc.get}, []string{tc.pct}); err == nil {
			t.Errorf("非法动作被接受 %+v", tc)
		}
	}
	rows, err := parseDiscountFormActions([]string{"", "free_shipping", "bogo", "set_price", "cheapest"}, []string{"", "9.90", "9.90", "0", "100"}, []string{"", "x", "3"}, []string{"", "x", "2"}, []string{"", "x", ""})
	if err != nil || len(rows) != 4 || rows[0].Value != 0 || rows[1].BuyQty != 3 || rows[1].GetQty != 2 || discountGiftPercent(rows[1].GetPct) != 100 || rows[2].Value != 0 || rows[3].Value != 100 {
		t.Fatalf("切换动作后读错字段 %+v %v", rows, err)
	}
}

func TestDiscountViewFacts(t *testing.T) {
	i18n.SetValueLoader(func(context.Context) (i18n.RuntimeValues, error) {
		return i18n.RuntimeValues{DefaultCurrency: "USD"}, nil
	})
	t.Cleanup(func() {
		i18n.SetValueLoader(func(context.Context) (i18n.RuntimeValues, error) { return i18n.RuntimeValues{}, nil })
	})
	svc := &Service{}
	list, err := svc.BuildDiscountRulesPage(t.Context(), nil, nil)
	if err != nil || list.BaseCurrency != "USD" {
		t.Fatalf("列表币种 %+v %v", list, err)
	}
	drawer, err := svc.BuildDiscountRuleDrawer(t.Context(), "p", "")
	if err != nil || drawer.BaseCurrency != "USD" {
		t.Fatalf("抽屉币种 %+v %v", drawer, err)
	}
	act := orderdto.DiscountRuleActionReq{Kind: "bogo", Option: discountActions["bogo"], EffectiveGetPct: 100, BuyQty: 2, GetQty: 1}
	data, err := json.MarshalCompat(act)
	if err != nil || string(data) != `{"kind":"bogo","value":0,"buyQty":2,"getQty":1}` {
		t.Fatalf("折扣展示字段污染 JSON %s %v", data, err)
	}
	buy, get, pct, ok := discountGiftParams(json.RawMessage(`{"buy_qty":9007199254740993,"get_qty":"9223372036854775807","get_percent":"25"}`))
	if !ok || buy != 9007199254740993 || get != 9223372036854775807 || pct != 25 {
		t.Fatalf("买赠数量失真 %d %d %d %v", buy, get, pct, ok)
	}
	for _, raw := range []string{`{"buy_qty":1,"get_qty":2,"get_percent":"1x"}`, `{"buy_qty":1.2,"get_qty":2}`, `{"buy_qty":"9223372036854775808","get_qty":1}`} {
		if _, _, _, valid := discountGiftParams(json.RawMessage(raw)); valid {
			t.Fatalf("错误的买赠参数 %s", raw)
		}
	}
}
