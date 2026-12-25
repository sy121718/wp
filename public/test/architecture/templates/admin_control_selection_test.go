package templates

import (
	"io/fs"
	"path/filepath"
	"testing"
)

// adminTemplatePath 按文件名在应用与 pkg/view/ui 两层源里找模板逻辑键。
func adminTemplatePath(t *testing.T, name string) string {
	t.Helper()
	for _, layer := range templateLayers(t) {
		var found string
		err := fs.WalkDir(layer.fsys, "admin", func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if (filepath.Base(p) == name || p == "admin/"+name) && found == "" {
				found = p
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历 %s 失败: %v", layer.name, err)
		}
		if found != "" {
			return found
		}
	}
	t.Fatalf("找不到模板 %s（admin/ 及其子目录，含 pkg/view/ui）", name)
	return ""
}

func adminTemplateSource(t *testing.T, name string) string {
	t.Helper()
	return layeredTemplateSource(t, adminTemplatePath(t, name))
}
