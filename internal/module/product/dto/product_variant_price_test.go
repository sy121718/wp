package productdto

import "testing"

func TestBUS007BatchPriceRejectsInvalidInputs(t *testing.T) {
	pid := "11111111-1111-1111-1111-111111111111"
	for _, tc := range []struct {
		name string
		req  BulkVariantPriceFormReq
	}{
		{name: "空价格", req: BulkVariantPriceFormReq{ProductID: pid, Price: ""}},
		{name: "NaN", req: BulkVariantPriceFormReq{ProductID: pid, Price: "NaN"}},
		{name: "Inf", req: BulkVariantPriceFormReq{ProductID: pid, Price: "Inf"}},
		{name: "负数", req: BulkVariantPriceFormReq{ProductID: pid, Price: "-1.5"}},
		{name: "非数字", req: BulkVariantPriceFormReq{ProductID: pid, Price: "abc"}},
		{name: "非法划线价", req: BulkVariantPriceFormReq{ProductID: pid, Price: "10", ComparePrice: "-2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.req.Validate(); err == nil {
				t.Fatalf("非法批量设价 %s 必须被拒绝", tc.name)
			}
		})
	}
	validZero := BulkVariantPriceFormReq{ProductID: pid, Price: "0"}
	if err := validZero.Validate(); err != nil {
		t.Fatalf("显式 0 价格应合法，实际：%v", err)
	}
}
