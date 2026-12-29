package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	json "go_wp/pkg/jsonx"
)

func TestOfflineBinding(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	if err := enroll(0, out, "GoWP"); err == nil {
		t.Fatal("空 ID 未拒绝")
	}
	if err := enroll(42, out, "GoWP"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{"": 0700, "qr.png": 0600, "binding.json": 0600} {
		info, err := os.Stat(filepath.Join(out, name))
		if err != nil || info.Mode().Perm() != want {
			t.Fatal(name, err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(out, "binding.json"))
	if err != nil {
		t.Fatal(err)
	}
	var bindings map[string]string
	if json.Unmarshal(raw, &bindings) != nil || len(bindings) != 1 || len(bindings["42"]) != 32 {
		t.Fatal("绑定内容不符")
	}
	code, err := os.ReadFile(filepath.Join(out, "qr.png"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(code)); err != nil {
		t.Fatal(err)
	}
	if err := enroll(42, out, "GoWP"); err == nil {
		t.Fatal("重复执行必须拒绝覆盖")
	}
	after, err := os.ReadFile(filepath.Join(out, "binding.json"))
	if err != nil || !bytes.Equal(raw, after) {
		t.Fatal("改写了已有绑定")
	}
}
