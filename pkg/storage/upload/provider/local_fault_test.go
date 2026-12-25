package uploadprovider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type failingReader struct {
	sent bool
	err  error
}

func (f *failingReader) Read(p []byte) (int, error) {
	if !f.sent {
		f.sent = true
		n := copy(p, "partial-data")
		return n, nil
	}
	return 0, f.err
}

func TestLocalUploadReadErrorCleansPartialFile(t *testing.T) {
	dir := t.TempDir()
	p := NewLocalProvider().(*localProvider)
	p.mu.Lock()
	p.inited = true
	p.rootDir = dir
	p.baseURL = "/uploads"
	p.maxSize = 1024
	p.mu.Unlock()

	sentinel := errors.New("stream broken")
	_, err := p.Upload(context.Background(), RuntimeConfig{}, File{
		Filename: "broken.txt",
		Reader:   &failingReader{err: sentinel},
	}, Request{ObjectKey: "sub/broken.txt"})
	if !errors.Is(err, sentinel) {
		t.Fatalf("应返回读流错误，实际 %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "sub/broken.txt")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("失败后不应遗留半成品文件，statErr=%v", statErr)
	}
}
