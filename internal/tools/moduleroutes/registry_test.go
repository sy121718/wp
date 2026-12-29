package moduleroutes

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRegistered(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, File)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		entry   string
		want    []string
		failure string
	}{
		{"", nil, ""},
		{"news.Manifest(), orderhttp.Manifest(),", []string{"notice", "order"}, ""},
		{"orderhttp.Manifest(), news.Manifest(),", []string{"order", "notice"}, ""},
		{"news.Manifest(), news.Manifest(),", nil, "重复登记"},
		{"unknown.Manifest(),", nil, "未识别"},
		{"other.Manifest(),", nil, "未识别"},
		{"news.Manifest(1),", nil, "未识别"},
		{"news.Manifest,", nil, "未识别"},
		{"news.ModuleManifest(),", nil, "未识别"},
		{"factory(news.Manifest()),", nil, "未识别"},
	} {
		src := `package routers
 import news "go_wp/internal/module/notice/http"
 import "go_wp/internal/module/order/http"
 import other "go_wp/internal/module/unrelated/other/http"
 // news.Manifest()
 func otherFunction(){ news.Manifest() }
 func ModuleManifests() []modulekit.Manifest {
  return []modulekit.Manifest{` + tt.entry + `}
 }`
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		ordered, err := Ordered(root)
		if tt.failure != "" {
			if err == nil || !strings.Contains(err.Error(), tt.failure) || !strings.Contains(err.Error(), "modules.go:") {
				t.Errorf("%q 未正确诊断 %v", tt.entry, err)
			}
			if _, err := Registered(root); err == nil {
				t.Errorf("体检接受了错误登记 %q", tt.entry)
			}
			continue
		}
		if err != nil || !slices.Equal(ordered, tt.want) {
			t.Errorf("%q 得到 %v, %v", tt.entry, ordered, err)
		}
		names, err := Registered(root)
		if err != nil || len(names) != len(tt.want) {
			t.Errorf("体检与主路由不一致 %q: %v, %v", tt.entry, names, err)
		}
		for _, name := range tt.want {
			if !names[name] {
				t.Errorf("体检漏掉 %s", name)
			}
		}
	}
}

func TestOrderedRejectsIndirectRegistry(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, File)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		"func (r *Router) ModuleManifests() []modulekit.Manifest {return []modulekit.Manifest{}}",
		"func ModuleManifests() any {return []modulekit.Manifest{}}",
		"func ModuleManifests[T any]() []modulekit.Manifest {return []modulekit.Manifest{}}",
		"func ModuleManifests() []modulekit.Manifest {return []other.Manifest{}}",
		"func ModuleManifests() []modulekit.Manifest {if true {return nil}; return []modulekit.Manifest{}}",
		"func ModuleManifests() []modulekit.Manifest {return []modulekit.Manifest{}};func ModuleManifests() []modulekit.Manifest {return nil}",
		"func other() []modulekit.Manifest { return []modulekit.Manifest{} }",
	} {
		if err := os.WriteFile(path, []byte("package routers\n"+body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Ordered(root); err == nil {
			t.Errorf("应拒绝含糊登记 %q", body)
		}
	}
}
