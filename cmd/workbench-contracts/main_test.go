package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

func TestWorkbenchContractCheckIsReadOnly(t *testing.T) {
	paths := []string{catalogJSPath, wireDeclarationsPath, catalogDeclarationsPath, browserDeclarationsPath, appJSONDeclarationsPath, actionDeclarationsPath}
	t.Chdir(t.TempDir())
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
	}
	js, err := builder.EditorContractsJS()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalogJSPath, js, 0644); err != nil {
		t.Fatal(err)
	}
	// 已有组件目录不能让缺失的声明绕过检查。
	if err := run(true); !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), wireDeclarationsPath) {
		t.Fatalf("缺少 TS 声明应报告路径：%v", err)
	}
	if err := run(false); err != nil {
		t.Fatal(err)
	}
	if err := run(true); err != nil {
		t.Fatalf("刚生成的 JS 和 TS 声明必须通过检查：%v", err)
	}

	first := make(map[string][]byte, len(paths))
	for _, path := range paths {
		var err error
		if first[path], err = os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(false); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, first[path]) {
			t.Fatalf("重复生成不一致：%s，错误 %v", path, err)
		}
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.WriteFile(path, original, 0644); err != nil {
					t.Error(err)
				}
			})
			const stale = "// 过期契约\n"
			if err := os.WriteFile(path, []byte(stale), 0644); err != nil {
				t.Fatal(err)
			}
			if err := run(true); err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("过期产物必须报出路径：%v", err)
			}
			if current, err := os.ReadFile(path); err != nil || string(current) != stale {
				t.Fatalf("检查不应覆盖过期产物，内容 %q，err=%v", current, err)
			}
		})
	}
}
