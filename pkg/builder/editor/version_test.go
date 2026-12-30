package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestVersionSortedKeysAndContent(t *testing.T) {
	// WalkDir 先访问 a/z，按完整键排序则 a.js 在前。大文件跨越多次读取。
	content := strings.Repeat("ab\x00", 30000)
	files := fstest.MapFS{
		"a/z":  {Data: []byte(content)},
		"a.js": {Data: []byte("x")},
		"b":    {},
	}
	got, err := Version(files)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("a.js\x00x\x00a/z\x00" + content + "\x00b\x00\x00"))
	if want := hex.EncodeToString(sum[:8]); got != want {
		t.Fatalf("资产版本为 %q，期望 %q", got, want)
	}
}

type versionErrorFS struct {
	fstest.MapFS
	readErr, closeErr error
}

func (v versionErrorFS) Open(name string) (fs.File, error) {
	f, err := v.MapFS.Open(name)
	if err != nil || name != "test.js" {
		return f, err
	}
	return &versionErrorFile{File: f, readErr: v.readErr, closeErr: v.closeErr}, nil
}

type versionErrorFile struct {
	fs.File
	readErr, closeErr error
}

func (f *versionErrorFile) Read(p []byte) (int, error) {
	if f.readErr != nil {
		return 0, f.readErr
	}
	return f.File.Read(p)
}

func (f *versionErrorFile) Close() error {
	return errors.Join(f.File.Close(), f.closeErr)
}

func TestVersionReadAndCloseErrors(t *testing.T) {
	readErr, closeErr := errors.New("读取失败"), errors.New("关闭失败")
	for _, tc := range []struct {
		name        string
		read, close error
	}{
		{"读取失败", readErr, nil},
		{"关闭失败", nil, closeErr},
		{"读取和关闭均失败", readErr, closeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := versionErrorFS{fstest.MapFS{"test.js": {Data: []byte("x")}}, tc.read, tc.close}
			got, err := Version(files)
			if got != "" || err == nil || !strings.Contains(err.Error(), "test.js") {
				t.Fatalf("失败时应返回空版本与文件名，实际为 %q, %v", got, err)
			}
			for _, want := range []error{tc.read, tc.close} {
				if want != nil && !errors.Is(err, want) {
					t.Errorf("错误 %v 未保留 %v", err, want)
				}
			}
		})
	}
}
