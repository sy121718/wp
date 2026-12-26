package productdto

import (
	"math"
	"testing"

	"go_wp/pkg/binding"
)

func TestPriceAndWeightRanges(t *testing.T) {
	for _, n := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1), PriceMax + 1, 0, 1} {
		for _, r := range []binding.Validator{
			&CreateReq{DefaultPrice: &n}, &UpdateReq{DefaultPrice: &n}, &CreateReq{Weight: &n}, &UpdateReq{Weight: &n},
			&CreateVariantReq{Price: &n}, &UpdateVariantReq{Price: &n}, &CreateVariantReq{ComparePrice: &n}, &UpdateVariantReq{ComparePrice: &n},
			&SaveVariantListReq{Rows: []VariantWriteRowReq{{}, {Price: &n}}}, &BulkVariantPriceReq{Price: n},
		} {
			if (r.Validate() == nil) != (n == 0 || n == 1) {
				t.Errorf("%T 对 %v 的校验错误", r, n)
			}
		}
	}
	if err := (&UpdateReq{ClearWeight: true, ClearDefaultPrice: true}).Validate(); err != nil {
		t.Fatal(err)
	}
}
