package productservice

import (
	"context"
	inventorycontract "go_wp/internal/module/inventory/contract"
	productcontract "go_wp/internal/module/product/contract"
	productmodel "go_wp/internal/module/product/model"
	json "go_wp/pkg/jsonx"
	"math"
	"testing"
)

func TestPurchaseTierBoundariesAndExactZero(t *testing.T) {
	r := &productmodel.PurchaseRuleEntity{MinimumQuantity: 2, Kind: "fixed", Tiers: json.RawMessage(`[{"minimumQuantity":3,"price":199},{"minimumQuantity":5,"price":0}]`)}
	for _, tc := range []struct {
		qty  int
		want int64
		bad  bool
	}{{1, 0, true}, {2, 300, false}, {3, 199, false}, {4, 199, false}, {5, 0, false}} {
		got, _, _, err := purchaseTierPrice(300, tc.qty, r)
		if (err != nil) != tc.bad || err == nil && got != tc.want {
			t.Fatalf("qty=%d price=%d err=%v", tc.qty, got, err)
		}
	}
	r.Kind = "percent"
	r.Tiers = json.RawMessage(`[{"minimumQuantity":2,"percentOff":99}]`)
	got, _, _, err := purchaseTierPrice(math.MaxInt64, 2, r)
	if err != nil || got != math.MaxInt64/100 {
		t.Fatalf("百分比中间乘法须精确无溢出: %d %v", got, err)
	}
	r.Kind = "broken"
	r.Tiers = json.RawMessage(`[]`)
	if _, _, _, err := purchaseTierPrice(1, 2, r); err == nil {
		t.Fatal("损坏规则不能悄悄当无阶梯")
	}
}

func TestBundleTierOrderSurchargeAndFrozenDemand(t *testing.T) {
	item := &productmodel.BundleItemEntity{ID: "choice", ItemProductID: "child", MinQty: 1, DefaultQty: 3, ExtraPriceCents: 50}
	v := &productmodel.PurchaseVariantRow{ID: "v", ProductID: "child", Enabled: true, PriceText: "10.00", SKULines: json.RawMessage(`[{"sku_code":"shared","qty":2}]`)}
	products := map[string]*productmodel.ProductEntity{"child": {ID: "child", Status: "published"}}
	rules := map[string]*productmodel.PurchaseRuleEntity{"child:": {ID: "child-rule", MinimumQuantity: 1, Kind: "fixed", Tiers: json.RawMessage(`[{"minimumQuantity":6,"price":900}]`)}}
	line := productcontract.PurchaseLineReq{Quantity: 2, Selections: []productcontract.PurchaseSelectionReq{{ItemID: "choice", VariantID: "v", Quantity: 3}}}
	quoted, err := quoteBundleSelections(line, []*productmodel.BundleItemEntity{item}, map[string]*productmodel.PurchaseVariantRow{"v": v}, products, rules, nil, purchaseBundleConfig{Pricing: "discount", DiscountPercent: 10, Minimum: 3, Maximum: 3})
	if err != nil {
		t.Fatal(err)
	}
	parent := &productmodel.PurchaseRuleEntity{ID: "parent-rule", MinimumQuantity: 1, Kind: "percent", Tiers: json.RawMessage(`[{"minimumQuantity":2,"percentOff":20}]`)}
	unit, _, _, err := purchaseTierPrice(quoted.base, 2, parent)
	// 2套×每套3件：子6件档900；2700×90%×80%=1944；每套额外150；合计4188。
	if err != nil || quoted.base != 2430 || quoted.extra != 150 || (unit+quoted.extra)*2 != 4188 || len(quoted.skus) != 1 || quoted.skus[0].SKUCode != "SHARED" || quoted.skus[0].Qty != 6 {
		t.Fatalf("组合顺序错误: %+v unit=%d err=%v", quoted, unit, err)
	}
	for _, bad := range []productcontract.PurchaseLineReq{{Quantity: 2}, {Quantity: 2, Selections: append(line.Selections, line.Selections...)}, {Quantity: 2, Selections: []productcontract.PurchaseSelectionReq{{ItemID: "forged", VariantID: "v", Quantity: 3}}}} {
		if _, err := quoteBundleSelections(bad, []*productmodel.BundleItemEntity{item}, map[string]*productmodel.PurchaseVariantRow{"v": v}, products, rules, nil, purchaseBundleConfig{Pricing: "fixed"}); err == nil {
			t.Fatalf("篡改选择未拒绝: %+v", bad)
		}
	}
}

func TestPurchaseAvailabilityRetainsFiniteBoundAlongsideUnknown(t *testing.T) {
	q := &productcontract.PurchaseLineQuote{Quantity: 2, Variant: &productcontract.VariantSnapshot{SKULines: []productcontract.SKUVariantLine{{SKUCode: "FINITE", Qty: 1}, {SKUCode: "UNKNOWN", Qty: 1}}}}
	facts := map[string]*inventorycontract.SKUAvailability{"FINITE": {SKUCode: "FINITE", Known: true, Available: 1}, "UNKNOWN": {SKUCode: "UNKNOWN", Known: false}}
	cap, known := purchaseAvailable(q, map[string]int64{"FINITE": 2, "UNKNOWN": 2}, facts)
	if cap == nil || *cap != 1 || known {
		t.Fatalf("未知不能抹去已知1件上限: cap=%v known=%t", cap, known)
	}
	facts["FINITE"].Available = 0
	cap, known = purchaseAvailable(q, map[string]int64{"FINITE": 2, "UNKNOWN": 2}, facts)
	if cap == nil || *cap != 0 || !known {
		t.Fatalf("任一必要SKU确定零即确定不可售: cap=%v known=%t", cap, known)
	}
	facts["FINITE"].Available = 5
	cap, known = purchaseAvailable(q, map[string]int64{"FINITE": 6, "UNKNOWN": 2}, facts)
	if cap == nil || *cap != 1 || known {
		t.Fatalf("其它行的相同SKU需求必须先扣除: cap=%v known=%t", cap, known)
	}
}

func TestPurchaseStockLimitWithoutWarehouse(t *testing.T) {
	for _, tc := range []struct {
		name     string
		limit    int
		separate bool
		want     int
		known    bool
		state    string
	}{
		{"售罄", 0, false, 0, true, "needs_adjustment"},
		{"同行合并", 3, false, 1, false, "needs_adjustment"},
		{"清单独立", 3, true, 3, false, "purchasable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			variants := map[string]*productmodel.PurchaseVariantRow{"v": {StockLimit: &tc.limit}}
			lines := []*productcontract.PurchaseLineQuote{}
			for range 2 {
				lines = append(lines, &productcontract.PurchaseLineQuote{PriceValid: true, State: "purchasable", Quantity: 2, Variant: &productcontract.VariantSnapshot{VariantID: "v"}})
			}
			if err := applyPurchaseAvailability(productcontract.PurchaseScope{AllowUnavailable: true, CompareIndividually: tc.separate}, lines, variants, nil); err != nil {
				t.Fatal(err)
			}
			for _, q := range lines {
				if q.Available == nil || *q.Available != tc.want || q.AvailabilityKnown != tc.known || q.State != tc.state {
					t.Fatalf("规格上限未生效: %+v", q)
				}
			}
		})
	}
}

func TestAvailabilityWithoutWarehouseKeepsExplicitZero(t *testing.T) {
	zero, positive := 0, 4
	facts, err := (&Service{}).variantAvailabilityFacts(context.Background(), "", []*productmodel.VariantEntity{
		{ID: "sold", StockLimit: &zero}, {ID: "unknown"}, {ID: "capped", StockLimit: &positive},
	})
	n, known := facts["sold"]
	if err != nil || !known || n != 0 || len(facts) != 1 {
		t.Fatalf("facts=%v err=%v", facts, err)
	}
}
