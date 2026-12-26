package productservice

import (
	"context"
	productdto "go_wp/internal/module/product/dto"
	productmodel "go_wp/internal/module/product/model"
	json "go_wp/pkg/jsonx"
	"testing"
)

func TestPricingDifferenceIsBusinessResult(t *testing.T) {
	svc := &Service{}
	for _, tc := range []struct {
		old, amount, diff float64
		status            string
	}{
		{12.3, 12.4, .1, "changed"}, {12.3, 12.3, 0, "unchanged"}, {66.99, 12.5, -54.49, "changed"},
	} {
		params, err := json.Marshal(map[string]float64{"amount": tc.amount})
		if err != nil {
			t.Fatal(err)
		}
		req, err := normalizePricingRequest(&productdto.PricingRuleReq{RuleType: "fixed_price", RuleParams: params, Scope: "sku", TargetID: "v1"})
		if err != nil {
			t.Fatal(err)
		}
		lines, _, err := svc.computePricingLines(context.Background(), req, []*pricingTarget{{product: &productmodel.ProductEntity{ID: "p1"}, variant: &productmodel.VariantEntity{ID: "v1", Price: tc.old}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 1 || lines[0].Diff != tc.diff || lines[0].Status != tc.status {
			t.Fatalf("差值/状态应来自相同算价结果：%+v", lines)
		}
	}
}

func TestPricingFormAndJSONHaveSameRule(t *testing.T) {
	req := productdto.PricingRuleReq{RuleType: "fixed_price", Scope: "sku", TargetID: "v1", Amount: "12.5"}
	fromForm, err := normalizePricingRequest(&req)
	if err != nil {
		t.Fatal(err)
	}
	req.Amount = ""
	req.RuleParams = json.RawMessage(`{"amount":12.5}`)
	fromJSON, err := normalizePricingRequest(&req)
	if err != nil || string(fromForm.ruleParams) != string(fromJSON.ruleParams) {
		t.Fatalf("表单和 JSON 的定价结果不一致 %v %v %v", fromForm, fromJSON, err)
	}
}

func TestPricingFormNumericInputs(t *testing.T) {
	for _, tc := range []struct{ rule, amount, multiplier, margin, want string }{
		{"fixed_price", " 0 ", "", "", "{\"amount\":0}"},
		{"cost_markup", "12.50", "", "", "{\"amount\":12.5}"},
		{"cost_multiple", "bad", "2", "", "{\"multiplier\":2}"},
		{"target_margin", "", "", "0.25", "{\"margin\":0.25}"},
	} {
		req := productdto.PricingRuleReq{RuleType: tc.rule, Scope: "sku", TargetID: "v1", Amount: tc.amount, Multiplier: tc.multiplier, Margin: tc.margin}
		got, err := normalizePricingRequest(&req)
		if err != nil || string(got.ruleParams) != tc.want {
			t.Errorf("%v 参数异常 %+v %v", tc, got, err)
		}
	}
	for _, bad := range []string{"", " ", "bad", "NaN", "+Inf", "-Inf", "1e999", "-1"} {
		req := productdto.PricingRuleReq{RuleType: "fixed_price", Scope: "sku", TargetID: "v1", Amount: bad}
		if _, err := normalizePricingRequest(&req); err == nil {
			t.Errorf("没有拒绝非法价格 %q", bad)
		}
	}
}
