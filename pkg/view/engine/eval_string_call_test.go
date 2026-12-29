package engine

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// 无额外参数时，reflect.Value.Call 传的是非 nil 空切片。
// 同一模板的每次执行都必须取本次作用域中的函数。
func TestStringCallArguments(t *testing.T) {
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("calls.jet", `{{ label("a", "<b>") }}|{{ "c" | label("d") }}|{{ "e" | label("f", _) }}|{{ label("g", label("h", "i")) }}|{{ label("j", "k", 1, 2, 3, 4, 5, 6) }}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"A", "B"} {
		vars := VarMap{}
		var calls []string
		vars.Set("label", func(a, b string, extra ...any) string {
			calls = append(calls, a)
			if extra == nil || (a != "j" && len(extra) != 0) || (a == "j" && len(extra) != 6) {
				t.Fatalf("参数 %q 的可变实参异常：%#v", a, extra)
			}
			return prefix + a + b
		})
		var out bytes.Buffer
		if err := tpl.Execute(&out, vars, nil); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(calls, ""); got != "acfhgj" {
			t.Fatalf("调用顺序异常：%q", got)
		}
		if want := strings.ReplaceAll("@a&lt;b&gt;|@cd|@fe|@g@hi|@jk", "@", prefix); out.String() != want {
			t.Fatalf("渲染结果为 %q，期望 %q", out.String(), want)
		}
	}
}

func TestStringCallInvalidConversion(t *testing.T) {
	set := NewSet(NewInMemLoader())
	set.AddGlobal("label", func(a, b string, args ...any) string {
		t.Fatal("实参不合法时不应调用函数")
		return ""
	})
	tpl, err := set.Parse("bad.jet", "\n"+`{{ label("a", .Bad) }}`)
	if err != nil {
		t.Fatal(err)
	}
	err = tpl.Execute(io.Discard, nil, map[string]any{"Bad": []int{1}})
	if err == nil || !strings.Contains(err.Error(), `bad.jet":2`) || !strings.Contains(err.Error(), "position 1") {
		t.Fatalf("参数错误未保留模板行号和参数位置：%v", err)
	}
}

func BenchmarkStringCall(b *testing.B) {
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("labels.jet", `{{ label("title", "标题") }}`)
	if err != nil {
		b.Fatal(err)
	}
	vars := VarMap{}
	vars.Set("label", func(a, b string, extra ...any) string { return b })
	b.ReportAllocs()
	for b.Loop() {
		if err := tpl.Execute(io.Discard, vars, nil); err != nil {
			b.Fatal(err)
		}
	}
}
