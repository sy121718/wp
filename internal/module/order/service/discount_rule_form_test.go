package orderservice

import (
	"testing"

	orderdto "go_wp/internal/module/order/dto"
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
