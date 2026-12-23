package productservice

import (
	"context"
	"testing"
	"time"

	inventorycontract "go_wp/internal/module/inventory/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
)

type pricingStock struct {
	inventorycontract.ProductStockPort
}

func (pricingStock) CostBySKU(context.Context, string, []string) (map[string]float64, error) {
	return map[string]float64{"A": 10, "B": 5, "FREE": 0}, nil
}

func TestPricingAndWarningUseWholeVariantCost(t *testing.T) {
	s := Service{invSvc: pricingStock{}, runtime: &productRuntimeCache{settingsCache: map[string]cachedProductSettings{
		"p": {val: productdto.ProductSettingsResp{WarnBelowCost: true}, expires: time.Now().Add(time.Minute)},
	}}}
	ctx := context.Background()
	target := func(id string, lines ...productmodel.SKULine) *pricingTarget {
		return &pricingTarget{product: &productmodel.ProductEntity{ID: "product"}, variant: &productmodel.VariantEntity{
			ID: id, SKUCode: id, SKULines: productmodel.EncodeSKULines(lines), Price: 20, Enabled: true,
		}}
	}
	pack := productmodel.SKULine{SKUCode: "a", Qty: 6}
	targets := []*pricingTarget{
		target("pack", pack),
		target("bundle", pack, productmodel.SKULine{SKUCode: "B", Qty: 2}),
		target("partial", pack, productmodel.SKULine{SKUCode: "missing", Qty: 1}),
		target("free", productmodel.SKULine{SKUCode: "FREE", Qty: 1}),
		target("empty"),
	}
	lines, counts, err := s.computePricingLines(ctx, &pricingRequest{projectID: "p", rule: lookupPricingRule(productenums.PricingRuleCostMultiple), ruleParams: []byte(`{"multiplier":1.5}`), rounding: productenums.PricingRoundingNone}, targets)
	if err != nil || counts.skipped != 2 || len(lines) != len(targets) {
		t.Fatalf("定价结果 %+v %v", counts, err)
	}
	for i, want := range []float64{90, 105, 20, 0, 20} {
		if lines[i].NewPrice != want || (lines[i].CostPrice == nil) != (i == 2 || i == 4) {
			t.Errorf("%d 定价明细 %+v", i, lines[i])
		}
	}
	var variants []*productdto.VariantResp
	for _, v := range targets {
		variants = append(variants, toVariantResp(v.variant))
	}
	if got := s.BelowCostWarning(ctx, "p", variants); len(got) != 2 || got[0] != "pack" || got[1] != "bundle" {
		t.Fatalf("预警不一致 %v", got)
	}
}
