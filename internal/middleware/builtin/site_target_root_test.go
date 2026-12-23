package builtin

import (
	"os"
	"path/filepath"
	"testing"

	"go_wp/pkg/publish"
)

func TestSiteTargetArtifactRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, root := range []string{"", "custom", t.TempDir()} {
		t.Setenv("GO_WP_ARTIFACT_ROOT", root)
		space, err := publish.SpaceRoot(publish.ActiveRoot(), "site")
		if err != nil {
			t.Fatal(err)
		}
		for _, active := range []string{space, publish.ActiveRoot()} {
			if err := os.MkdirAll(active, 0755); err != nil {
				t.Fatal(err)
			}
			for entry, subdir := range map[string]string{"valid": "artifacts/hash", "sibling": "artifacts-copy/hash", "base": "artifacts"} {
				dir := filepath.Join(publish.DefaultArtifactRoot(), subdir)
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(entry), 0644); err != nil {
					t.Fatal(err)
				}
				base, err := filepath.Abs(active)
				if err != nil {
					t.Fatal(err)
				}
				dest, err := filepath.Abs(dir)
				if err != nil {
					t.Fatal(err)
				}
				rel, err := filepath.Rel(base, dest)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(rel, filepath.Join(active, entry)); err != nil {
					t.Fatal(err)
				}
				got := resolveTargetAt(active, entry)
				if entry == "valid" {
					if got.file != filepath.Join(dest, "index.html") {
						t.Errorf("%s %s 未命中 %+v", active, entry, got)
					}
				} else if got.dir != "" || got.file != "" {
					t.Errorf("%s %s 越界 %+v", active, entry, got)
				}
			}
		}
	}
}
