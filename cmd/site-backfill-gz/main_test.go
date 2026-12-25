package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectActiveArtifactDirsHandlesAbsoluteAndRelativeSymlinks(t *testing.T) {
	base := t.TempDir()
	activeRoot := filepath.Join(base, "active")
	absDir := filepath.Join(base, "artifacts", "abs123")
	relDir := filepath.Join(base, "artifacts", "rel456")
	for _, d := range []string{activeRoot, filepath.Join(activeRoot, "en"), absDir, relDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// 绝对软链
	if err := os.Symlink(absDir, filepath.Join(activeRoot, "abs-page")); err != nil {
		t.Fatal(err)
	}
	// 重复指向同一绝对目录，应去重
	if err := os.Symlink(absDir, filepath.Join(activeRoot, "en", "abs-dup")); err != nil {
		t.Fatal(err)
	}
	// 相对软链
	rel, err := filepath.Rel(activeRoot, relDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rel, filepath.Join(activeRoot, "rel-page")); err != nil {
		t.Fatal(err)
	}

	got, err := collectActiveArtifactDirs(activeRoot)
	if err != nil {
		t.Fatalf("collectActiveArtifactDirs 失败: %v", err)
	}
	if len(got) != 2 || got[0] != filepath.Clean(absDir) || got[1] != filepath.Clean(relDir) {
		t.Fatalf("得到 %v，期望 [%s %s]", got, filepath.Clean(absDir), filepath.Clean(relDir))
	}
}

func TestShortDirNameHandlesShortAndLongNames(t *testing.T) {
	cases := []struct {
		dir  string
		want string
	}{
		{"/tmp/a", "a"},
		{"/tmp/abc123", "abc123"},
		{"/tmp/123456789012", "123456789012"},
		{"/tmp/1234567890123456", "123456789012"},
	}
	for _, tc := range cases {
		if got := shortDirName(tc.dir); got != tc.want {
			t.Errorf("shortDirName(%q) = %q，期望 %q", tc.dir, got, tc.want)
		}
	}
}

func TestWriteFileAtomicSuccessAndCleanupOnError(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "index.html.gz")
	payload := []byte("gzip-content")
	if err := writeFileAtomic(dst, payload, 0o644); err != nil {
		t.Fatalf("writeFileAtomic 失败: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("文件内容 = %q，期望 %q", got, payload)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o644 {
		t.Fatalf("文件权限 = %o，期望 0644", mode)
	}

	// 制造 Rename 失败：目标位置是一个非空目录
	badDst := filepath.Join(dir, "not-a-file")
	if err := os.MkdirAll(filepath.Join(badDst, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(badDst, payload, 0o644); err == nil {
		t.Fatal("期望 Rename 到目录失败")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("失败后不应残留临时文件: %s", e.Name())
		}
	}
}
