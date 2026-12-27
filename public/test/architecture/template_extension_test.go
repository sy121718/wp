package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplicationTemplatesUseHTML(t *testing.T) {
	root := os.DirFS(repoRoot(t))
	for _, dir := range []string{"internal/templates", "internal/builder", "pkg/builder", "pkg/view/ui", "cmd/ui-showcase/templates"} {
		err := fs.WalkDir(root, dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(name), ".jet") {
				t.Errorf("%s 请改为 .html 并同步加载、嵌入和引用路径", name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
