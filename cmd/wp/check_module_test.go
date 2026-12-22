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
	for _, mod := range []string{"project", "order"} {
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
			for _, want := range []string{"module_dir", "manifest", "lang_zh_CN", "lang_en_US", "router_wiring", "sql_sys_permission", "sql_sys_casbin_rule", "sql_sys_menus", "missing=0"} {
				if !strings.Contains(out, want) {
					t.Fatalf("输出缺少 %q：\n%s", want, out)
				}
			}
		})
	}
}

func TestCheckModuleDetectsMissingItems(t *testing.T) {
	root := t.TempDir()
	mustMkdirAll(t, filepath.Join(root, "internal/module/demo/inbound/http"))
	mustMkdirAll(t, filepath.Join(root, "public/lang/zh-CN"))
	mustMkdirAll(t, filepath.Join(root, "public/lang/en-US"))
	mustMkdirAll(t, filepath.Join(root, "internal/routers"))
	mustMkdirAll(t, filepath.Join(root, "public/schema/tables"))

	// 故意保留 module_dir 与 zh-CN，缺失 manifest.go、en-US/demo.json、router 引用与 SQL 前缀。
	mustWriteFile(t, filepath.Join(root, "public/lang/zh-CN/demo.json"), "{}\n")
	// 放置一个相似名模块 demo_extra 的引用与 SQL 行，验证不会误命中 demo。
	mustWriteFile(t, filepath.Join(root, "internal/routers/install_demo.go"), "package routers\nimport _ \"go_wp/internal/module/demo_extra/inbound/http\"\n")
	mustWriteFile(t, filepath.Join(root, "public/schema/tables/sys_permission.sql"), "INSERT INTO public.sys_permission VALUES (1, 'demo_extra:list', 'x', 'demo_extra', '/api/demo_extra/list', 'GET');\n")
	mustWriteFile(t, filepath.Join(root, "public/schema/tables/sys_casbin_rule.sql"), "INSERT INTO public.sys_casbin_rule VALUES (1, 'p', '1', '/api/demo_extra/list', 'GET', 'demo_extra:list', NULL, NULL);\n")
	mustWriteFile(t, filepath.Join(root, "public/schema/tables/sys_menus.sql"), "INSERT INTO public.sys_menus VALUES (1, 'demo_extra:list', 'x', 0, 1, '/admin/demo_extra');\n")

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
		"internal/module/demo/inbound/http/manifest.go",
		"[pass   ] (必需) lang_zh_CN",
		"[missing] (必需) lang_en_US",
		"public/lang/en-US/demo.json",
		"[missing] (必需) router_wiring",
		"[warn   ] (建议) sql_sys_permission",
		"[warn   ] (建议) sql_sys_casbin_rule",
		"[warn   ] (建议) sql_sys_menus",
		"pass=2 warn=3 missing=3",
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
