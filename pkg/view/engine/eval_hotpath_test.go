package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestCallCommonSignatures(t *testing.T) {
	page := executionTemplate(t, `{{show(row.absent)}}|{{"a" | combine("b", _)}}|{{label("c","d")}}|{{path("e")}}|{{path("f","first",.v)}}|{{path("g","second",.v)}}|{{allow("h")}}|{{allow("i","GET")}}|{{"j" | allow("POST")}}`)
	var extra [][]any
	var methods [][]string
	vars := VarMap{}.Set("row", map[string]any{})
	vars.Set("show", func(value any) string {
		if value != nil {
			t.Fatalf("缺键未传 nil：%#v", value)
		}
		return "ok"
	})
	vars.Set("combine", func(a, b string) string { return a + b })
	vars.Set("label", func(name string, args ...any) string { return name + args[0].(string) })
	vars.Set("path", func(name string, args ...any) (string, error) { extra = append(extra, args); return name, nil })
	vars.Set("allow", func(name string, args ...string) bool { methods = append(methods, args); return name != "i" })
	var out strings.Builder
	if err := page.Execute(&out, vars, map[string]any{"v": 42}); err != nil || out.String() != "ok|ba|cd|e|f|g|true|false|true" {
		t.Fatalf("渲染结果 %q，错误 %v", out.String(), err)
	}
	if !reflect.DeepEqual(extra, [][]any{{}, {"first", 42}, {"second", 42}}) || !reflect.DeepEqual(methods, [][]string{{}, {"GET"}, {"POST"}}) {
		t.Fatalf("可变参数应保留非 nil 空切片和独立的实参：%#v %#v", extra, methods)
	}
}

func TestCallCommonErrorAndCancel(t *testing.T) {
	page := executionTemplate(t, `{{path("x")}}`)
	stop := errors.New("call stopped")
	vars := VarMap{}.Set("path", func(string, ...any) (string, error) { return "late", stop })
	var out strings.Builder
	if err := page.Execute(&out, vars, nil); err == nil || !strings.Contains(err.Error(), stop.Error()) || out.Len() != 0 {
		t.Fatalf("未传播双返回错误：%q %v", out.String(), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	vars.Set("path", func(string, ...any) (string, error) { cancel(); return "late", stop })
	if err := page.ExecuteContext(ctx, &out, vars, nil); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("应优先处理取消：%q %v", out.String(), err)
	}
}

func TestCallCommonReflectGuards(t *testing.T) {
	hidden := reflect.ValueOf(struct{ value string }{"private"}).Field(0)
	normal := reflect.ValueOf("public")
	for _, tc := range []struct {
		name string
		fn   func(any) string
		arg  reflect.Value
	}{
		{"nil", nil, normal},
		{"private", func(any) string { t.Fatal("不应读取未导出字段"); return "" }, hidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if p := recover(); p == nil || !strings.Contains(fmt.Sprint(p), "reflect") {
					t.Fatalf("应保留反射调用的访问检查：%v", p)
				}
			}()
			if _, err := new(Runtime).evalPipeCallExpression(reflect.ValueOf(tc.fn), CallArgs{}, &tc.arg); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestResolveLocalShadowAndUpdates(t *testing.T) {
	set := NewSet(NewInMemLoader()).AddGlobal("apple", "global")
	root := VarMap{}.Set("apple", "root")
	st := &Runtime{escapeeWriter: &escapeeWriter{set: set}}
	st.scope = &st.rootScope
	st.variables = root
	check := func(key, want string) {
		t.Helper()
		if got, err := st.resolve(key); err != nil || got.String() != want {
			t.Fatalf("变量 %q 得到 %v，期望 %q，错误 %v", key, got, want, err)
		}
	}
	st.newScope()
	// 同首字节和长度的名字会命中同一标记，仍需找准完整变量名。
	st.Let("amber", "local")
	check("apple", "root")
	root.Set("apple", "updated")
	check("apple", "updated")
	st.newScope()
	st.Let("apple", "shadow")
	check("apple", "shadow")
	if err := st.Set("amber", "changed"); err != nil {
		t.Fatal(err)
	}
	check("amber", "changed")
	st.releaseScope(st.scope)
	st.newScope()
	check("apple", "updated")
	delete(root, "apple")
	check("apple", "global")
	set.AddGlobal("apple", "new")
	check("apple", "new")
	st.LetGlobal("apple", "outside")
	check("apple", "outside")
}

func BenchmarkCallCommonSignatures(b *testing.B) {
	page := executionTemplate(b, `{{if allow("a","GET")}}{{show(path("b","id",.))}}{{end}}`)
	vars := VarMap{}.Set("allow", func(string, ...string) bool { return true }).
		Set("show", func(v any) string { return v.(string) }).
		Set("path", func(s string, args ...any) (string, error) { return s, nil })
	b.ReportAllocs()
	for b.Loop() {
		if err := page.Execute(io.Discard, vars, "123"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkResolveNested(b *testing.B) {
	st := &Runtime{}
	st.scope = &st.rootScope
	st.variables = VarMap{}.Set("target", "outer")
	for range 6 {
		st.newScope()
		st.Let("row", "row")
		st.Let("label", "inner")
	}
	for _, name := range []string{"label", "target"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := st.resolve(name); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
