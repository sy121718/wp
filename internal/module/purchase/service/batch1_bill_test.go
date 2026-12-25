package purchaseservice

import (
	"context"
	"math"
	"testing"

	purchaseenums "go_wp/internal/module/purchase/enums"
)

func TestBatch1RecordBillRejectsNonFiniteAndExtraDecimals(t *testing.T) {
	svc := &Service{}
	for _, bad := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1), 10.009, 1e13} {
		_, err := svc.RecordBill(context.Background(), &BillReq{
			ProjectID: "p-1", SourceID: "s-1", Amount: bad,
		})
		if err == nil || err.Error() != purchaseenums.ErrInvalidParam {
			t.Fatalf("RecordBill(%v) 应返回 ErrInvalidParam，实际 %v", bad, err)
		}
	}
}
