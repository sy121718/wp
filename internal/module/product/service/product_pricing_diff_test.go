package productservice

import (
	"testing"

	productmodel "go_wp/internal/module/product/model"
)

// TestAdjustmentItemDiffUsesCents 回归：差额必须按「分」相减，
// 直接用 float64 相减会把 88.9 - 100 写成 -11.099999999999994。
func TestAdjustmentItemDiffUsesCents(t *testing.T) {
	cases := []struct {
		oldPrice, newPrice, want float64
	}{
		{100, 88.9, -11.1},
		{88.9, 100, 11.1},
		{19.99, 9.99, -10},
		{0, 0, 0},
	}
	for _, tc := range cases {
		rows := adjustmentItemResps([]*productmodel.PriceAdjustmentItemEntity{
			{ID: "i1", ProductID: "p1", VariantID: "v1", SKUCode: "SKU-1", OldPrice: tc.oldPrice, NewPrice: tc.newPrice},
		}, map[string]string{"p1": "商品一"})
		if len(rows) != 1 {
			t.Fatalf("应产出 1 行，实际 %d", len(rows))
		}
		if rows[0].Diff != tc.want {
			t.Errorf("%v → %v 的差额 = %v，期望 %v", tc.oldPrice, tc.newPrice, rows[0].Diff, tc.want)
		}
	}
}
