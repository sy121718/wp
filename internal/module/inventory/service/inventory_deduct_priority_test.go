package inventoryservice

import "testing"

func TestDeductCandidatesMatchBySKUCodeWithoutVariantID(t *testing.T) {
	candidates := []*deductCandidate{
		{
			variantID:     "",
			warehouseID:   "wh-1",
			skuCode:       "UX-SKU-001",
			available:     80,
			reserved:      5,
			trackQuantity: true,
		},
	}
	byVar, bySKU := indexDeductCandidates(candidates, 1)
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

	// 释放方向应使用 reserved 数量
	byVarRel, bySKURel := indexDeductCandidates(candidates, -1)
	candsRel, _ := pickDeductCandidates("var-1", "UX-SKU-001", byVarRel, bySKURel)
	if len(candsRel) != 1 || candsRel[0].available != 5 {
		t.Fatalf("release available = %+v, want 5", candsRel)
	}
}
