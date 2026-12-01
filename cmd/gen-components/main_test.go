package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverAndGenerateDeterministic(t *testing.T) {
	root := t.TempDir()
	compBase := filepath.Join(root, "pkg/builder/components")
	extBase := filepath.Join(root, "internal/builder/extensions")

	writeFile := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeFile("pkg/builder/components/zeta/zeta.go", "package zeta\nfunc init() { core.Register(nil, nil) }\n")
	writeFile("pkg/builder/components/alpha/alpha.go", "package alpha\nfunc init() { core.Register(nil, nil) }\n")
	writeFile("pkg/builder/components/_template/tpl.go", "package tpl\nfunc init() { core.Register(nil, nil) }\n")
	writeFile("pkg/builder/components/helper/helper.go", "package helper\nfunc Help() {}\n")
	writeFile("internal/builder/extensions/presets/presets.go", "package presets\n")
	writeFile("internal/builder/extensions/cart/cart.go", "package cart\nfunc init() { core.Register(nil, nil) }\n")

	if err := os.MkdirAll(compBase, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(extBase, 0o755); err != nil {
		t.Fatal(err)
	}

	// check 模式在未生成前必须失败。
	if err := run(root, true); err == nil {
		t.Fatal("未生成文件时 -check 应当失败")
	}

	// 正常生成。
	if err := run(root, false); err != nil {
		t.Fatalf("run(false): %v", err)
	}

	got, err := os.ReadFile(filepath.Join(compBase, "builtins.go"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if !strings.Contains(s, `_ "go_wp/pkg/builder/components/alpha"`) ||
		!strings.Contains(s, `_ "go_wp/pkg/builder/components/zeta"`) ||
		strings.Index(s, "alpha") > strings.Index(s, "zeta") {
		t.Fatalf("builtins.go 未按字典序包含组件:\n%s", s)
	}
	if strings.Contains(s, "_template") || strings.Contains(s, "helper") {
		t.Fatalf("builtins.go 不应包含模板或非组件包:\n%s", s)
	}

	extGot, err := os.ReadFile(filepath.Join(extBase, "extensions.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(extGot), "presets") || !strings.Contains(string(extGot), "cart") {
		t.Fatalf("extensions.go 内容不符合预期:\n%s", string(extGot))
	}

	// 生成后 -check 必须通过。
	if err := run(root, true); err != nil {
		t.Fatalf("生成后 -check 应当通过: %v", err)
	}
}
