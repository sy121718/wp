package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckModuleRealCompleteModules(t *testing.T) {
	for _, mod := range []string{"project", "order", "fx"} {
		t.Run(mod, func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			d, err := newDispatcher("", stdout, stderr)
			if err != nil {
				t.Fatalf("构造 dispatcher 失败: %v", err)
			}
			code := d.Execute(context.Background(), []string{"check:module", mod})
			if code != 0 {
				t.Fatalf("完整模块 %s 应返回 0，实际 %d\nstdout:\n%s\nstderr:\n%s", mod, code, stdout.String(), stderr.String())
			}
			out := stdout.String()
			for _, want := range []string{"module_dir", "manifest", "lang_zh_CN", "lang_en_US", "router_wiring", "sql_sys_resource", "sql_sys_casbin_rule", "missing=0"} {
				if !strings.Contains(out, want) {
					t.Fatalf("输出缺少 %q：\n%s", want, out)
				}
			}
		})
	}
}

func TestCheckModuleDetectsMissingItems(t *testing.T) {
	root := t.TempDir()
	mustMkdirAll(t, filepath.Join(root, "internal/module/demo/http"))
	mustMkdirAll(t, filepath.Join(root, "public/lang/zh-CN"))
	mustMkdirAll(t, filepath.Join(root, "public/lang/en-US"))
	mustMkdirAll(t, filepath.Join(root, "internal/routers"))
	mustMkdirAll(t, filepath.Join(root, "public/schema/tables"))

	// 故意保留 module_dir 与 zh-CN，缺失 manifest.go、en-US/demo.json、router 引用与 SQL 前缀。
	mustWriteFile(t, filepath.Join(root, "public/lang/zh-CN/demo.json"), "{}\n")
	// 放置一个相似名模块 demo_extra 的引用与 SQL 行，验证不会误命中 demo。
	mustWriteFile(t, filepath.Join(root, "internal/routers/install_demo.go"), "package routers\nimport _ \"go_wp/internal/module/demo_extra/http\"\n")
	mustWriteFile(t, filepath.Join(root, "public/schema/tables/sys_resource.sql"), "INSERT INTO public.sys_resource VALUES (1, 'demo_extra:list', 'x', 'demo_extra', '/api/demo_extra/list', 'GET');\n")
	mustWriteFile(t, filepath.Join(root, "public/schema/tables/sys_casbin_rule.sql"), "INSERT INTO public.sys_casbin_rule VALUES (1, 'p', '1', '/api/demo_extra/list', 'GET', 'demo_extra:list', NULL, NULL);\n")

	d, stdout, stderr := newTestDispatcher(t, nil)
	d.root = root

	code := d.Execute(context.Background(), []string{"check:module", "demo"})
	if code != 1 {
		t.Fatalf("缺必须项时应返回 1，实际 %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"[pass   ] (必需) module_dir",
		"[missing] (必需) manifest",
		"internal/module/demo/http",
		"[pass   ] (必需) lang_zh_CN",
		"[missing] (必需) lang_en_US",
		"public/lang/en-US/demo.json",
		"[missing] (必需) router_wiring",
		"[warn   ] (建议) sql_sys_resource",
		"[warn   ] (建议) sql_sys_casbin_rule",
		"pass=2 warn=2 missing=3",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("输出未精确定位 %q：\n%s", want, out)
		}
	}
}

func TestCheckModuleInvalidArgs(t *testing.T) {
	d, _, stderr := newTestDispatcher(t, nil)
	if code := d.Execute(context.Background(), []string{"check:module"}); code != 2 {
		t.Fatalf("缺少模块名应返回 2，实际 %d", code)
	}
	if code := d.Execute(context.Background(), []string{"check:module", "../bad"}); code != 2 {
		t.Fatalf("非法模块名应返回 2，实际 %d", code)
	}
	if !strings.Contains(stderr.String(), "非法") {
		t.Fatalf("stderr 应提示非法模块名，实际 %q", stderr.String())
	}
}

func mustMkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckRegisteredModules(t *testing.T) {
	d, err := newDispatcher("", new(bytes.Buffer), new(bytes.Buffer))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(d.root, "internal/module"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		report := checkModuleWiring(d.root, entry.Name())
		for _, item := range report.Items {
			if item.Status == modStatusMissing {
				t.Errorf("%s: %s %s", entry.Name(), item.Name, item.Detail)
			}
		}
	}
}
