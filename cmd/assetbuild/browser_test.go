package main

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestBrowserArchiveMatchesUnpacked(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	files, err := browserFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := buildBrowserArchive(root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := buildBrowserArchive(root)
	if err != nil || !bytes.Equal(a.data, b.data) {
		t.Fatalf("两次打包结果不同 %v", err)
	}
	z, err := zip.NewReader(bytes.NewReader(a.data), int64(len(a.data)))
	if err != nil || len(z.File) != len(files) || z.File[0].Name != "manifest.json" {
		t.Fatal(err)
	}
	for i, entry := range z.File {
		f, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil || entry.Name != files[i].rel || !bytes.Equal(data, files[i].data) {
			t.Fatal(entry.Name, err)
		}
	}
}
