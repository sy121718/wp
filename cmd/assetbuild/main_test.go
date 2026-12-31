package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticFilesIncludesInMemoryFreshAssets(t *testing.T) {
	root := t.TempDir()
	for _, dir := range staticRoots {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	freshRel := "pkg/view/ui/assets/js/ui/fresh_only.js"
	payload := bytes.Repeat([]byte("console.log(1);\n"), 400) // > precompressThreshold
	fresh := map[string][]byte{freshRel: payload}

	out, err := buildPrecompressed(root, fresh)
	if err != nil {
		t.Fatalf("buildPrecompressed: %v", err)
	}
	wantGZ := freshRel + ".gz"
	found := false
	for _, g := range out {
		if g.rel == wantGZ {
			found = true
			if len(g.data) == 0 {
				t.Fatalf("%s 压缩字节为空", wantGZ)
			}
		}
	}
	if !found {
		t.Fatalf("未对内存产物 %s 生成预压缩文件，得到: %v", freshRel, func() []string {
			var names []string
			for _, g := range out {
				names = append(names, g.rel)
			}
			return names
		}())
	}

	// 写盘后再次运行，产物字节必须完全一致（确定性）。
	abs := filepath.Join(root, filepath.FromSlash(freshRel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	out2, err := buildPrecompressed(root, fresh)
	if err != nil {
		t.Fatalf("second buildPrecompressed: %v", err)
	}
	if len(out2) != len(out) || !bytes.Equal(out[0].data, out2[0].data) || !strings.HasSuffix(out2[0].rel, ".gz") {
		t.Fatalf("二次生成结果不一致")
	}
}

func TestGitignoreManagedBlock(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := []generated{
		{rel: "pkg/view/ui/assets/js/ui/b.js"},
		{rel: "pkg/view/ui/assets/js/ui/a.js"},
	}
	if err := checkGitignoreBlock(root, files); err == nil {
		t.Fatal("缺少受管区块时 checkGitignoreBlock 应报错")
	}
	if err := writeGitignoreBlock(root, files); err != nil {
		t.Fatalf("writeGitignoreBlock: %v", err)
	}
	if err := checkGitignoreBlock(root, files); err != nil {
		t.Fatalf("写入后校验应通过: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if !strings.Contains(string(got), "/app\n") ||
		strings.Index(string(got), "/pkg/view/ui/assets/js/ui/a.js") > strings.Index(string(got), "/pkg/view/ui/assets/js/ui/b.js") {
		t.Fatalf(".gitignore 内容异常:\n%s", string(got))
	}
}

func TestStaticFilesAfterMovingComponent(t *testing.T) {
	root := t.TempDir()
	for _, dir := range staticRoots {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	old := filepath.Join(root, "pkg/view/ui/assets/js/ui/moved.js")
	if err := os.MkdirAll(filepath.Dir(old), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte(markerTS+"old"), 0644); err != nil {
		t.Fatal(err)
	}
	target := "internal/templates/static/js/ui/moved.js"
	files, err := staticFiles(root, map[string][]byte{target: []byte("new")})
	if err != nil || len(files) != 1 || files[0].repoRel != target {
		t.Fatalf("迁移后应只保留新产物 %v %v", files, err)
	}
	if err := os.WriteFile(old, []byte("handwritten"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := staticFiles(root, map[string][]byte{target: []byte("new")}); err == nil {
		t.Fatal("手写脚本冲突仍应报错")
	}
}

func TestUICSSIndexDeterministic(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, uiCSSSrcDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, source string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("01-buttons.css", ".btn { color: red; }")
	write("00-head.css", "/* 中文注释 */\n[hidden] { display: none; }")
	src, index, err := buildUICSS(root)
	if err != nil {
		t.Fatal(err)
	}
	next, table, err := buildUICSS(root)
	if err != nil || !bytes.Equal(src, next) || !bytes.Equal(index, table) {
		t.Fatalf("样式或索引重复生成不一致: %v", err)
	}
	start := bytes.Index(src, []byte("@layer components"))
	if start < 0 || !bytes.Contains(index, fmt.Appendf(nil, `{"head", %d}`, start)) ||
		!bytes.Contains(index, fmt.Appendf(nil, `{"buttons", %d}`, len(src))) {
		t.Fatalf("分片偏移未对齐 UTF-8 字节边界: %s", index)
	}
	write("02-buttons.css", ".btn { color: green; }")
	if _, _, err := buildUICSS(root); err == nil {
		t.Fatal("重复分片名应阻断构建")
	}
}
