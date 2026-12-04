package engine

import (
	"strings"
	"testing"
)

func TestRangeOverIterSeq(t *testing.T) {
	seq := func(yield func(int) bool) {
		for i := 1; i <= 3; i++ {
			if !yield(i) {
				return
			}
		}
	}
	tpl := newTestTemplate(t, "{{range v := seq}}[{{v}}]{{end}}")
	var out strings.Builder
	if err := tpl.Execute(&out, make(VarMap).Set("seq", seq), nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if got, want := out.String(), "[1][2][3]"; got != want {
		t.Fatalf("iter.Seq range = %q, 期望 %q", got, want)
	}
}

func TestRangeOverIterSeq2(t *testing.T) {
	seq2 := func(yield func(string, int) bool) {
		for _, kv := range [][2]any{{"a", 1}, {"b", 2}} {
			if !yield(kv[0].(string), kv[1].(int)) {
				return
			}
		}
	}
	tpl := newTestTemplate(t, "{{range k, v := pairs}}{{k}}={{v}};{{end}}")
	var out strings.Builder
	if err := tpl.Execute(&out, make(VarMap).Set("pairs", seq2), nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if got, want := out.String(), "a=1;b=2;"; got != want {
		t.Fatalf("iter.Seq2 range = %q, 期望 %q", got, want)
	}
}

func TestRangeOverEmptyIterSeqHitsElse(t *testing.T) {
	seq := func(yield func(int) bool) {}
	tpl := newTestTemplate(t, "{{range v := seq}}[{{v}}]{{else}}empty{{end}}")
	var out strings.Builder
	if err := tpl.Execute(&out, make(VarMap).Set("seq", seq), nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if got, want := out.String(), "empty"; got != want {
		t.Fatalf("空 iter.Seq 应走 else，得到 %q", got)
	}
}
