package engine

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type ctxTestKey struct{}

func newTestTemplate(t *testing.T, source string) *Template {
	t.Helper()
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("ctx-test.jet", source)
	if err != nil {
		t.Fatalf("解析模板失败: %v", err)
	}
	return tpl
}

func TestExecuteContextExposesRequestContext(t *testing.T) {
	var got any
	probe := RendererFunc(func(r *Runtime) { got = r.RequestContext().Value(ctxTestKey{}) })

	tpl := newTestTemplate(t, "{{ probe }}")
	vars := make(VarMap).Set("probe", probe)

	ctx := context.WithValue(context.Background(), ctxTestKey{}, "req-42")
	if err := tpl.ExecuteContext(ctx, new(strings.Builder), vars, nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if got != "req-42" {
		t.Fatalf("RequestContext 未携带请求级值: %v", got)
	}
}

func TestExecuteWithoutContextUsesBackground(t *testing.T) {
	var got context.Context
	probe := RendererFunc(func(r *Runtime) { got = r.RequestContext() })

	tpl := newTestTemplate(t, "{{ probe }}")
	if err := tpl.Execute(new(strings.Builder), make(VarMap).Set("probe", probe), nil); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if got == nil || got.Err() != nil {
		t.Fatalf("未传 ctx 时应回落到 context.Background()，得到 %v", got)
	}
}

// 模板点上下文（Context()）与请求级 context 必须是两件事，不能互相覆盖。
func TestRuntimeContextStillReturnsDotValue(t *testing.T) {
	var dot any
	probe := RendererFunc(func(r *Runtime) { dot = r.Context().Interface() })

	tpl := newTestTemplate(t, "{{ probe }}")
	vars := make(VarMap).Set("probe", probe)
	ctx := context.WithValue(context.Background(), ctxTestKey{}, "req-7")

	if err := tpl.ExecuteContext(ctx, new(strings.Builder), vars, map[string]string{"page": "home"}); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	m, ok := dot.(map[string]string)
	if !ok || m["page"] != "home" {
		t.Fatalf("Context() 应返回模板点值，得到 %#v", dot)
	}
}

func TestRuntimeErrorCarriesTemplateAndScopeKeys(t *testing.T) {
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("scope-err.jet", "{{ missing.field }}")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	vars := make(VarMap).Set("orderNo", "A-1")

	err = tpl.Execute(new(strings.Builder), vars, nil)
	if err == nil {
		t.Fatal("期望执行期错误")
	}
	var te *TemplateError
	if !errors.As(err, &te) {
		t.Fatalf("期望 *TemplateError，得到 %T: %v", err, err)
	}
	if !strings.HasSuffix(te.Template, "scope-err.jet") || te.Line <= 0 {
		t.Fatalf("模板名/行号缺失: template=%q line=%d", te.Template, te.Line)
	}
	found := false
	for _, k := range te.ScopeKeys {
		if k == "orderNo" {
			found = true
		}
	}
	if !found {
		t.Fatalf("ScopeKeys 应包含出错时可见变量 orderNo，得到 %v", te.ScopeKeys)
	}
	if !strings.Contains(te.Error(), "Jet Runtime Error") {
		t.Fatalf("错误文本形状改变了: %q", te.Error())
	}
}

func TestParseErrorCarriesTemplateAndLine(t *testing.T) {
	set := NewSet(NewInMemLoader())
	_, err := set.Parse("bad.jet", "{{ if }}")
	if err == nil {
		t.Fatal("期望解析错误")
	}
	var te *TemplateError
	if !errors.As(err, &te) {
		t.Fatalf("期望 *TemplateError，得到 %T", err)
	}
	if !strings.HasSuffix(te.Template, "bad.jet") || te.Line <= 0 {
		t.Fatalf("解析错误缺少模板名/行号: %#v", te)
	}
	if !strings.HasPrefix(te.Error(), "template: /bad.jet:") {
		t.Fatalf("解析错误文本形状改变了: %q", te.Error())
	}
}
