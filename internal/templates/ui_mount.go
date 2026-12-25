package templates

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"

	"go_wp/pkg/builder/editor"
	"go_wp/pkg/view/ui"
)

// 公共 UI 模板属主在 pkg/view/ui，业务模板留在应用。
// 两者按逻辑键挂进同一复合 FS：先查框架，再查应用；同名即冲突，显式报错，
// 不做逐模板 fallback 搜索，也不允许应用覆盖公共控件形成第二套 UI。

// compositeFS 是按优先级叠加的只读模板源。
type compositeFS struct {
	layers []layer
	files  []string
}

type layer struct {
	name string
	fsys fs.FS
}

func newUICompositeFS(app fs.FS) (*compositeFS, error) {
	c := &compositeFS{layers: []layer{
		{name: "pkg/view/ui", fsys: ui.TemplatesFS()},
		// 编辑器区域模板与检查器/大纲片段：通用结构归工具，业务布局与面板归应用。
		{name: "pkg/builder/editor", fsys: editor.TemplatesFS()},
		{name: "app", fsys: app},
	}}
	if err := c.indexFiles(); err != nil {
		return nil, err
	}
	return c, nil
}

// indexFiles 在同一次遍历中建立文件索引并拒绝重复的逻辑键。
func (c *compositeFS) indexFiles() error {
	seen := map[string]string{}
	for _, l := range c.layers {
		err := fs.WalkDir(l.fsys, ".", func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			if prev, dup := seen[p]; dup {
				return fmt.Errorf("模板逻辑键 %q 同时存在于 %s 与 %s（每个逻辑键只能有一个属主）", p, prev, l.name)
			}
			seen[p] = l.name
			c.files = append(c.files, p)
			return nil
		})
		if err != nil {
			return err
		}
	}
	sort.Strings(c.files)
	return nil
}

func (c *compositeFS) Open(name string) (fs.File, error) {
	for _, l := range c.layers {
		f, err := l.fsys.Open(name)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
