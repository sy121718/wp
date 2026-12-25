package mediaservice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteLocalFileAtomicSuccessAndNoTempResidue(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "variant.webp")

	if err := writeLocalFile(target, []byte("hello-variant")); err != nil {
		t.Fatalf("writeLocalFile 失败: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读取目标文件失败: %v", err)
	}
	if string(got) != "hello-variant" {
		t.Fatalf("内容不符: %q", string(got))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir 失败: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".variant-") {
			t.Fatalf("不应残留临时文件: %s", e.Name())
		}
	}
}

func TestWriteLocalFileFailurePreservesExistingTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "subdir-as-target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatalf("Mkdir 失败: %v", err)
	}
	if err := writeLocalFile(target, []byte("overwrite")); err == nil {
		t.Fatalf("目标为目录时 writeLocalFile 应失败")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir 失败: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".variant-") {
			t.Fatalf("失败后应清理临时文件，发现残留: %s", e.Name())
		}
	}
}
