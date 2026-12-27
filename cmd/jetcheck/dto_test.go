package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeComponent 在临时目录里造一个组件目录（Go 视图结构 + Jet 模板）。
func writeComponent(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

// TestCheckComponentDTOFlagsUnknownField 校验模板引用视图里不存在的字段会被抓出来。
func TestCheckComponentDTOFlagsUnknownField(t *testing.T) {
	dir := writeComponent(t, map[string]string{
		"demo.go": "package demo\n\ntype View struct {\n\tTitle string\n}\n",
	})

	issues := checkComponentDTO("demo/demo.html", `<h2>{{ .V.Title }}</h2><p>{{ .V.Missing }}</p>`, dir)
	if len(issues) != 1 {
		t.Fatalf("应报 1 条问题，实际 %d：%v", len(issues), issues)
	}
	if !strings.Contains(issues[0], ".V.Missing") || !strings.Contains(issues[0], "Title") {
		t.Fatalf("问题内容不符：%s", issues[0])
	}
}

// TestCheckComponentDTOResolvesEmbeddedView 校验跨包嵌入字段不会被误报。
//
// layoutslot 的 View 嵌入了 globalref.View，Slot / RefID / Reason 都在那边；
// 解析不到跨包嵌入就会把它们误判成「字段不存在」。
func TestCheckComponentDTOResolvesEmbeddedView(t *testing.T) {
	dir := filepath.Join("..", "..", "pkg", "builder", "components", "layoutslot")
	if _, err := os.Stat(filepath.Join(dir, "layoutslot.go")); err != nil {
		t.Skipf("仓库内组件目录不可用: %v", err)
	}
	issues := checkComponentDTO("layoutslot.html", `{{ .V.Slot }}{{ .V.RefID }}{{ .V.Reason }}{{ .V.HasHeaderShell }}`, dir)
	if len(issues) != 0 {
		t.Fatalf("跨包嵌入字段被误报：%v", issues)
	}
}

// TestCheckComponentDTOSkipsWithoutView 校验没有视图结构体的目录不参与检查。
func TestCheckComponentDTOSkipsWithoutView(t *testing.T) {
	dir := writeComponent(t, map[string]string{
		"demo.go": "package demo\n\ntype Props struct {\n\tTitle string\n}\n",
	})
	if issues := checkComponentDTO("demo/demo.html", `{{ .V.Anything }}`, dir); len(issues) != 0 {
		t.Fatalf("没有 View 时不应报问题：%v", issues)
	}
}
