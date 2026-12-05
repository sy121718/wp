package engine

import (
	"strings"
	"testing"
)

// TestSafeNavigationExpression 校验 `a?.b`：左侧为空时短路成 nil，不报渲染失败。
func TestSafeNavigationExpression(t *testing.T) {
	type inner struct{ Name string }
	type data struct {
		User *inner
		None *inner
	}

	loader := NewInMemLoader()
	set := NewSet(loader)
	loader.Set("t", `[{{ .User?.Name }}][{{ .None?.Name }}]`)

	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, data{User: &inner{Name: "小代码酱"}}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got, want := out.String(), `[小代码酱][]`; got != want {
		t.Fatalf("安全导航输出不符：got=%q want=%q", got, want)
	}
}

// TestCoalesceExpression 校验 `a ?? b`：只把 nil 当空，空字符串与 0 是真实值。
func TestCoalesceExpression(t *testing.T) {
	type data struct {
		Empty   string
		Zero    int
		NilStr  *string
		Filled  string
		NilAny  any
		RealAny any
	}
	filled := "兜底"
	loader := NewInMemLoader()
	set := NewSet(loader)
	loader.Set("t", `[{{ .NilStr ?? "默认" }}][{{ .Filled ?? "默认" }}][{{ .Empty ?? "默认" }}][{{ .Zero ?? 9 }}][{{ .NilAny ?? .Filled }}][{{ .RealAny ?? "默认" }}]`)

	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, data{Filled: filled, RealAny: 42}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := `[默认][兜底][][0][兜底][42]`
	if got := out.String(); got != want {
		t.Fatalf("空值合并输出不符：got=%q want=%q", got, want)
	}
}

// TestCoalesceChain 校验 `a ?? b ?? c` 从左到右取第一个非 nil。
func TestCoalesceChain(t *testing.T) {
	type data struct{ A, B, C *string }
	last := "第三个"
	loader := NewInMemLoader()
	set := NewSet(loader)
	loader.Set("t", `{{ .A ?? .B ?? .C }}`)

	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, data{C: &last}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := out.String(); got != "第三个" {
		t.Fatalf("多级空值合并不符：got=%q", got)
	}
}

// TestSafeNavigationWithoutNil 校验非空路径仍正常取值，且与普通点号等价。
func TestSafeNavigationWithoutNil(t *testing.T) {
	type leaf struct{ Value string }
	type mid struct{ Leaf *leaf }
	type root struct{ Mid *mid }

	loader := NewInMemLoader()
	set := NewSet(loader)
	loader.Set("t", `{{ .Mid?.Leaf?.Value }}`)

	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, root{Mid: &mid{Leaf: &leaf{Value: "深层"}}}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := out.String(); got != "深层" {
		t.Fatalf("多级安全导航不符：got=%q", got)
	}
}

// TestSafeNavigationCoversIndex 校验 `a?.b[0].c`：`?.` 的短路要覆盖其后的下标与其后的普通字段，
// nil 切片与 nil 指针短路；非 nil 空切片的越界仍是模板错误。
func TestSafeNavigationCoversIndex(t *testing.T) {
	type tmpItem struct{ Title string }
	type tmpOrder struct{ Items []tmpItem }
	type tmpData struct{ Order *tmpOrder }

	cases := []struct {
		name string
		data tmpData
		want string
	}{
		{name: "Items 为 nil", data: tmpData{Order: &tmpOrder{}}, want: "[]"},

		{name: "Order 为 nil", data: tmpData{}, want: "[]"},
		{name: "Items 有元素", data: tmpData{Order: &tmpOrder{Items: []tmpItem{{Title: "x"}}}}, want: "[x]"},
	}

	loader := NewInMemLoader()
	set := NewSet(loader)
	loader.Set("t", `[{{ .Order?.Items[0].Title }}]`)

	tpl, err := set.GetTemplate("t")
	if err != nil {
		t.Fatalf("GetTemplate: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			if err := tpl.Execute(&out, nil, tc.data); err != nil {
				t.Fatalf("Execute err=%v", err)
			}
			if got := out.String(); got != tc.want {
				t.Fatalf("输出不符：got=%q want=%q", got, tc.want)
			}
		})
	}

	// 普通下标（无 `?`）必须保持原样报错：静默容错只属于显式写了 `?.` 的链路。
	type tmpPlain struct{ Items []tmpItem }
	loader.Set("plain", `[{{ .Items[0] }}]`)
	plain, err := set.GetTemplate("plain")
	if err != nil {
		t.Fatalf("GetTemplate plain: %v", err)
	}
	var plainOut strings.Builder
	if err := plain.Execute(&plainOut, nil, tmpPlain{}); err == nil {
		t.Fatalf("普通下标应报错，实际 err=nil out=%q", plainOut.String())
	}
}

// TestSafeNavigationIndexPropagation 守护安全链跨节点的粘性：嵌套下标与括号包裹
// 也要继承 `?.` 的短路，否则 `?.` 只在紧邻的一跳有效。
func TestSafeNavigationIndexPropagation(t *testing.T) {
	type tmpItem struct{ Title string }
	type tmpOrder struct{ Items []tmpItem }
	type tmpData struct{ Order *tmpOrder }

	cases := []struct {
		name   string
		source string
		data   tmpData
	}{
		{name: "嵌套下标", source: `[{{ .Order?.Items[0][0].Title }}]`, data: tmpData{}},
		{name: "括号包裹下标", source: `[{{ (.Order?.Items)[0].Title }}]`, data: tmpData{}},
	}

	loader := NewInMemLoader()
	set := NewSet(loader)
	for _, tc := range cases {
		loader.Set(tc.name, tc.source)
		tpl, err := set.GetTemplate(tc.name)
		if err != nil {
			t.Fatalf("%s GetTemplate: %v", tc.name, err)
		}
		var out strings.Builder
		if err := tpl.Execute(&out, nil, tc.data); err != nil {
			t.Fatalf("%s Execute err=%v", tc.name, err)
		}
		if got := out.String(); got != "[]" {
			t.Fatalf("%s 输出不符：got=%q want=%q", tc.name, got, "[]")
		}
	}

}

func TestSafeNavigationRetainsIndexErrors(t *testing.T) {
	type order struct{ Items []string }
	for _, tc := range []struct {
		name, source string
		data         *order
	}{
		{"空切片越界", `{{ .Order?.Items[0] }}`, &order{Items: []string{}}},
		{"正数越界", `{{ .Order?.Items[2] }}`, &order{Items: []string{"x"}}},
		{"负数越界", `{{ .Order?.Items[-1] }}`, &order{Items: []string{"x"}}},
		{"错误下标类型", `{{ .Order?.Items["bad"] }}`, &order{Items: []string{"x"}}},
		{"标量下标", `{{ .Order?.Items[0][false] }}`, &order{Items: []string{"x"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loader := NewInMemLoader()
			loader.Set("bad", tc.source)
			tpl, err := NewSet(loader).GetTemplate("bad")
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err := tpl.Execute(&out, nil, map[string]any{"Order": tc.data}); err == nil {
				t.Fatalf("真实下标错误被吞掉，输出 %q", out.String())
			}
		})
	}
}

func TestSafeNavigationSkipsIndexEvaluationOnNil(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("nil", `[{{ .Order?.Items[explode()] }}]`)
	set := NewSet(loader)
	called := false
	set.AddGlobal("explode", func() int { called = true; return 0 })
	tpl, err := set.GetTemplate("nil")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := tpl.Execute(&out, nil, map[string]any{"Order": nil}); err != nil {
		t.Fatal(err)
	}
	if called || out.String() != "[]" {
		t.Fatalf("空链应跳过下标求值：called=%v out=%q", called, out.String())
	}
}
