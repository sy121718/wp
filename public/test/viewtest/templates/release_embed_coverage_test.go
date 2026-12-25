package templates

import (
	uipkg "go_wp/pkg/view/ui"
	"io/fs"
	"os"
	"testing"
)

// releaseTemplateLayer 是一层模板源：应用磁盘目录或 pkg/view/ui 的 embed。
type releaseTemplateLayer struct {
	name string
	fsys fs.FS
}

// templateLayers 返回应用磁盘模板与 pkg/view/ui 公共模板两层源。
func templateLayers(t *testing.T) []releaseTemplateLayer {
	t.Helper()
	return []releaseTemplateLayer{
		{name: "app", fsys: os.DirFS(".")},
		{name: "pkg/view/ui", fsys: uipkg.TemplatesFS()},
	}
}

// readTemplateSource 按逻辑键从任一层源读模板正文。
func layeredTemplateSource(t *testing.T, name string) string {
	t.Helper()
	for _, layer := range templateLayers(t) {
		if b, err := fs.ReadFile(layer.fsys, name); err == nil {
			return string(b)
		}
	}
	t.Fatalf("两层源都读不到模板 %s", name)
	return ""
}
