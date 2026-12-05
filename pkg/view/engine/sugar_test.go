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
