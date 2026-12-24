package test

import (
	"go_wp/pkg/web"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRoutePortActionNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo_router.go")
	if err := os.WriteFile(path, []byte(`
 g.Action().POST("/save",h.Save).Name("admin.save")
 pages.Scene("demo").POST("/delete",h.Delete).Action().Name("admin.delete")
 `), 0600); err != nil {
		t.Fatal(err)
	}
	r := web.New(nil)
	if err := registerNamedRoutesFromFile(r, "/admin", path); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"admin.save", "admin.delete"} {
		if !slices.Contains(r.RouteNames(), name) {
			t.Errorf("未识别 %s", name)
		}
	}
}
