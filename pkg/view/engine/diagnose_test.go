package engine

import (
	"errors"
	"strings"
	"testing"
)

func TestDiagnoseReturnsSnippetInDevelopmentMode(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("dev.jet", "line1\nline2\nline3\n{{ missing.field }}\nline5\nline6\nline7\nline8")
	set := NewSet(loader, WithSafeWriter(nil), InDevelopmentMode())
	tpl, err := set.GetTemplate("dev.jet")
	if err != nil {
		t.Fatalf("取模板失败: %v", err)
	}

	execErr := tpl.Execute(new(strings.Builder), nil, nil)
	if execErr == nil {
		t.Fatal("期望执行期错误")
	}
	d, ok := set.Diagnose(execErr)
	if !ok {
		t.Fatalf("Diagnose 未能识别 TemplateError: %v", execErr)
	}
	if d.Line != 4 {
		t.Fatalf("错误行号 = %d，期望 4", d.Line)
	}
	if !strings.Contains(d.Snippet, ">    4 | {{ missing.field }}") {
		t.Fatalf("片段未标记错误行:\n%s", d.Snippet)
	}
	if !strings.Contains(d.Snippet, "     1 | line1") {
		t.Fatalf("片段缺少前文:\n%s", d.Snippet)
	}
	if !strings.Contains(d.Snippet, "     8 | line8") {
		t.Fatalf("片段缺少后文:\n%s", d.Snippet)
	}
}

func TestDiagnoseOmitsSnippetInReleaseMode(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("rel.jet", "{{ missing.field }}")
	set := NewSet(loader, WithSafeWriter(nil)) // 默认 Release 语义
	tpl, err := set.GetTemplate("rel.jet")
	if err != nil {
		t.Fatalf("取模板失败: %v", err)
	}
	execErr := tpl.Execute(new(strings.Builder), nil, nil)
	if execErr == nil {
		t.Fatal("期望执行期错误")
	}
	d, ok := set.Diagnose(execErr)
	if !ok {
		t.Fatal("Diagnose 未能识别 TemplateError")
	}
	if d.Snippet != "" {
		t.Fatalf("Release 模式不得读取/泄漏源码片段，得到:\n%s", d.Snippet)
	}
	if d.Template == "" || d.Line <= 0 {
		t.Fatalf("诊断缺少模板名/行号: %#v", d)
	}
}

func TestDiagnoseRejectsPlainError(t *testing.T) {
	set := NewSet(NewInMemLoader())
	if _, ok := set.Diagnose(errors.New("boom")); ok {
		t.Fatal("普通错误不应被当成 TemplateError")
	}
}
