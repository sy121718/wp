package utils

import (
	"reflect"
	"testing"
)

func TestMergeTrimmed(t *testing.T) {
	cases := []struct {
		name   string
		single string
		many   []string
		opts   []Option
		want   []string
	}{
		{name: "空输入返回空", single: "  ", many: nil, want: nil},
		{name: "单值优先并去除空白", single: " a ", many: []string{"b", " a ", "", "  b  ", "c"}, want: []string{"a", "b", "c"}},
		{name: "全部为空跳过", single: "", many: []string{" ", "\t", "\n"}, want: nil},
		{name: "先列表后单值保持首次出现顺序", single: " a ", many: []string{"b", " a ", "c"}, opts: []Option{ManyFirst()}, want: []string{"b", "a", "c"}},
		{name: "列表先出现时单值不重复追加", single: "b", many: []string{"a", " b "}, opts: []Option{ManyFirst()}, want: []string{"a", "b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MergeTrimmed(tc.single, tc.many, tc.opts...); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("MergeTrimmed(%q,%v)=%v, want %v", tc.single, tc.many, got, tc.want)
			}
		})
	}
}

func TestMergeTrimmedLower(t *testing.T) {
	got := MergeTrimmed(" Paid ", []string{"PAID", "shipped", " Shipped ", "", "completed"}, Lower())
	want := []string{"paid", "shipped", "completed"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := MergeTrimmed("  ", []string{" ", ""}, Lower()); len(got) != 0 {
		t.Fatalf("全空应返回空切片，实际 %v", got)
	}
	got = MergeTrimmed("B", []string{"a", " b "}, Lower(), ManyFirst())
	want = []string{"a", "b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("组合选项 got %v, want %v", got, want)
	}
}

func TestMergePositive(t *testing.T) {
	got := MergePositive(2, []int64{0, -1, 2, 3, 3, 1})
	want := []int64{2, 3, 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := MergePositive(0, []int64{-1, 0}); len(got) != 0 {
		t.Fatalf("全非正数应返回空切片，实际 %v", got)
	}
	gotU := MergePositive(uint64(3), []uint64{0, 5, 3, 5, 1})
	wantU := []uint64{3, 5, 1}
	if !reflect.DeepEqual(gotU, wantU) {
		t.Fatalf("uint64 got %v, want %v", gotU, wantU)
	}
}
