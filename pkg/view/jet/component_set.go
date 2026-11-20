package jet

import (
	"fmt"
	"io/fs"
	"os"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/view/ui"
)

// NewComponentSet 从磁盘目录构造包含公共控件的组件模板集。
func NewComponentSet(dir string) (*jet.Set, error) {
	loader, err := NewComponentLoader(os.DirFS(dir))
	if err != nil {
		return nil, err
	}
	return NewJetSetFromLoader(loader, false, []string{"", ".jet"}), nil
}

// NewComponentLoader 将组件源与公共 ui/*.jet 控件装到同一逻辑根，不引入后台模板。
func NewComponentLoader(fsys fs.FS) (*FSLoader, error) {
	var files []string
	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, name)
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("读取组件模板目录失败: %w", err)
	}
	loader := NewFSLoader(fsys, files)
	shared := ui.TemplatesFS()
	controls, err := fs.Glob(shared, "ui/*.jet")
	if err != nil {
		return nil, err
	}
	for _, name := range controls {
		src, err := fs.ReadFile(shared, name)
		if err != nil {
			return nil, err
		}
		if err := loader.AddInline(name, src); err != nil {
			return nil, err
		}
	}
	return loader, nil
}
