package utils

import (
	"reflect"
	"testing"
)

func TestMergeTrimmedStrings(t *testing.T) {
	cases := []struct {
		name   string
		single string
		many   []string
		want   []string
	}{
		{name: "空输入返回空", single: "  ", many: nil, want: nil},
		{name: "单值优先并去除空白", single: " a ", many: []string{"b", " a ", "", "  b  ", "c"}, want: []string{"a", "b", "c"}},
		{name: "全部为空跳过", single: "", many: []string{" ", "\t", "\n"}, want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MergeTrimmedStrings(tc.single, tc.many); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("MergeTrimmedStrings(%q,%v)=%v, want %v", tc.single, tc.many, got, tc.want)
			}
		})
	}
}

func TestMergeLowerTrimmedStrings(t *testing.T) {
	got := MergeLowerTrimmedStrings(" Paid ", []string{"PAID", "shipped", " Shipped ", "", "completed"})
	want := []string{"paid", "shipped", "completed"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := MergeLowerTrimmedStrings("  ", []string{" ", ""}); len(got) != 0 {
		t.Fatalf("全空应返回空切片，实际 %v", got)
	}
}

func TestMergePositiveInt64(t *testing.T) {
	got := MergePositiveInt64(2, []int64{0, -1, 2, 3, 3, 1})
	want := []int64{2, 3, 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := MergePositiveInt64(0, []int64{-1, 0}); len(got) != 0 {
		t.Fatalf("全非正数应返回空切片，实际 %v", got)
	}
}
