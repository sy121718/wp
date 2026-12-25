package templates

import (
	uipkg "go_wp/pkg/view/ui"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// releaseTemplateRoots 是 release loader 必须覆盖的模板逻辑根。
// 应用侧磁盘目录与 pkg/view/ui 的公共 UI 目录共同组成发布模板集。
var releaseTemplateRoots = []string{"admin", "workbench", "site"}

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

// pageTemplateFiles 列出全部发布模板逻辑键（两层源、逻辑键同形）。
func pageTemplateFiles(t *testing.T) []string {
	t.Helper()
	roots := append(append([]string{}, releaseTemplateRoots...), "admin/partials", "partials")
	seen := map[string]bool{}
	var files []string
	for _, layer := range templateLayers(t) {
		for _, root := range roots {
			err := fs.WalkDir(layer.fsys, root, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					if os.IsNotExist(walkErr) || walkErr == fs.ErrNotExist {
						return nil
					}
					return walkErr
				}
				if d.IsDir() || (!strings.HasSuffix(p, ".html") && !strings.HasSuffix(p, ".jet")) {
					return nil
				}
				if seen[p] {
					return nil
				}
				seen[p] = true
				files = append(files, p)
				return nil
			})
			if err != nil {
				t.Fatalf("遍历模板根 %s（%s）失败：%v", root, layer.name, err)
			}
		}
	}
	if len(files) == 0 {
		t.Fatal("没有找到任何模板文件，扫描根可能写错了")
	}
	return files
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
