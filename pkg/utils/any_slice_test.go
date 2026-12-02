package utils

import "testing"

func TestAnySliceKeepsOrderAndShape(t *testing.T) {
	type row struct{ ID int }
	in := []row{{ID: 3}, {ID: 1}, {ID: 2}}
	out := AnySlice(in)
	if len(out) != len(in) {
		t.Fatalf("长度 %d，期望 %d", len(out), len(in))
	}
	for i := range in {
		got, ok := out[i].(row)
		if !ok || got != in[i] {
			t.Fatalf("第 %d 项投影错误：%#v", i, out[i])
		}
	}
}

func TestAnySliceEmptyInputIsEmptyNotNil(t *testing.T) {
	out := AnySlice([]string(nil))
	if out == nil || len(out) != 0 {
		t.Fatalf("空输入应返回非 nil 空切片，实际 %#v", out)
	}
}

func TestAnySliceDoesNotAliasInput(t *testing.T) {
	in := []int{1, 2}
	out := AnySlice(in)
	in[0] = 9
	if out[0] != 1 {
		t.Fatalf("输出不应跟随输入修改：%#v", out)
	}
}
