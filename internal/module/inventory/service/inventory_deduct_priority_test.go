package inventoryservice

import "testing"

func TestDeductCandidatesMatchBySKUCodeWithoutVariantID(t *testing.T) {
	candidates := []*deductCandidate{
		{
			variantID:     "",
			warehouseID:   "wh-1",
			skuCode:       "UX-SKU-001",
			available:     80,
			trackQuantity: true,
		},
	}
	byVar, bySKU := indexDeductCandidates(candidates)
	cands, ckey := pickDeductCandidates("var-1", "ux-sku-001", byVar, bySKU)
	if ckey != "sku:UX-SKU-001" {
		t.Fatalf("ckey = %q, want sku:UX-SKU-001", ckey)
	}
	pieces, err := allocatePieces(cands, 0, 2)
	if err != nil {
		t.Fatalf("allocatePieces 失败: %v", err)
	}
	if len(pieces) != 1 || pieces[0].warehouseID != "wh-1" || pieces[0].skuCode != "UX-SKU-001" || pieces[0].take != 2 {
		t.Fatalf("pieces = %+v", pieces)
	}

	if got, _ := pickDeductCandidates("var-1", "missing", map[string][]deductCandidate{"var-1": cands}, bySKU); len(got) != 0 {
		t.Fatal("明确 SKU 缺失时不能改扣变体下其他 SKU")
	}
}
