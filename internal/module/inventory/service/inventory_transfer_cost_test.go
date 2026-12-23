package inventoryservice

import "testing"

// 移动加权平均成本：旧在库 10 件 @2 + 调入 10 件 @4 → 3。
func TestWeightedAvgCost(t *testing.T) {
	old := 2.0
	cases := []struct {
		name    string
		oldQty  int
		oldCost *float64
		addQty  int
		addCost float64
		want    float64
	}{
		{"加权合并", 10, &old, 10, 4, 3},
		{"旧数量为零取本次", 0, &old, 10, 6, 6},
		{"旧成本为空取本次", 5, nil, 3, 9, 9},
	}
	for _, c := range cases {
		got := movingAverageUnitCost(c.oldQty, c.oldCost, c.addQty, c.addCost)
		if got != c.want {
			t.Fatalf("%s: 期望 %v，实际 %v", c.name, c.want, got)
		}
	}
}
