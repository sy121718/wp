package test_test

import (
	"slices"
	"testing"

	"go_wp/pkg/test"
)

func TestShrinkSequence(t *testing.T) {
	original := []int{0, 1, 2, 3, 4, 5, 6, 7}
	calls := 0
	replay := func(ops []int) string {
		calls++
		if !slices.Contains(ops, 2) {
			return "未创建"
		}
		if slices.Contains(ops, 6) {
			return "重复入库"
		}
		return ""
	}
	got := test.ShrinkSequence(original, "重复入库", 40, replay)
	if !slices.Equal(got, []int{2, 6}) || original[1] != 1 {
		t.Fatalf("丢失同源故障或污染原序列：%v / %v", got, original)
	}
	calls = 0
	got = test.ShrinkSequence(original, "其他错误", 3, replay)
	if calls != 3 || !slices.Equal(got, original) {
		t.Fatalf("重放预算或错误类别失效：%d / %v", calls, got)
	}
}
