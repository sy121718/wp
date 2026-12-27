package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScaffoldCreatesComponentAndRejectsDuplicate(t *testing.T) {
	root := t.TempDir()
	opts := options{name: "demowidget", display: "示例", hint: "测试", interactive: true}
	if err := scaffold(root, opts); err != nil {
		t.Fatalf("scaffold: %v", err)
	}
	wantFiles := []string{
		"pkg/builder/components/demowidget/demowidget.go",
		"pkg/builder/components/demowidget/jet.go",
		"pkg/builder/components/demowidget/demowidget.html",
		"pkg/builder/components/demowidget/demowidget.css",
		"pkg/builder/components/demowidget/demowidget_test.go",
		"pkg/builder/components/demowidget/enhance.ts",
		"pkg/builder/components/demowidget/assets/enhance.js",
	}
	for _, rel := range wantFiles {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("缺少生成文件 %s: %v", rel, err)
		}
	}
	if err := scaffold(root, opts); err == nil {
		t.Fatal("重复目录应当报错")
	}
}
