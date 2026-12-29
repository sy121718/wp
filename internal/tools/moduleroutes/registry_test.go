package moduleroutes

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegistered(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, File)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		entry             string
		valid, registered bool
	}{
		{"", true, false},
		{"admin(news.Manifest, news.NewNoticeModule),", true, true},
		{"admin(news.Manifest, news.NewNoticeModule), mounted(news.Manifest, w.news),", false, false},
		{"admin(unknown.Manifest, news.NewNoticeModule),", false, false},
	} {
		src := `package routers
 import news "go_wp/internal/module/notice/http"
 // admin(news.Manifest, news.NewNoticeModule)
 func other(){ mounted(news.Manifest, nil) }
 func (w *moduleWiring) moduleRoutes() []moduleRoute{
  return []moduleRoute{` + tt.entry + `}
 }`
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		names, err := Registered(root)
		if (err == nil) != tt.valid || names["notice"] != tt.registered {
			t.Errorf("%q 得到 %v, %v", tt.entry, names, err)
		}
	}
}
