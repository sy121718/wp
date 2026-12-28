package userservice

import (
	"slices"
	"testing"
)

func TestSavedLoginPriorityAndLimit(t *testing.T) {
	member := []string{"a", "b", "c", "d"}
	merged, overflow := mergeSaved(member, []string{"b", "e", "f", "g"}, comparisonLimit)
	if overflow || !slices.Equal(merged, []string{"a", "b", "c", "d", "e", "f", "g"}) {
		t.Fatalf("未保持原顺序：%v", merged)
	}
	for range 10 {
		merged, overflow = mergeSaved(merged, []string{"h", "i", "j", "k"}, comparisonLimit)
		if !overflow || !slices.Equal(merged, []string{"a", "b", "c", "d", "e", "f", "g", "h"}) {
			t.Fatalf("登录绕过上限：%v", merged)
		}
	}
}
