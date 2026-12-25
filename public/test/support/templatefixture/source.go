// Package templatefixture 为应用模板集成测试和源码门禁提供磁盘夹具。
// 生产嵌入与加载器的覆盖由 internal/templates 的包内单元测试独立验证。
package templatefixture

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/editor"
	engine "go_wp/pkg/view/engine"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/view/ui"
)

// SourceDir 返回应用模板真源目录，不依赖测试包所在位置。
func SourceDir() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		candidate := filepath.Join(dir, "internal/templates")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return candidate
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			panic("无法定位仓库模板目录")
		}
		dir = parent
	}
}

// Source 合成公共 UI、编辑器及指定应用模板，保留逻辑路径并拒绝重名。
func Source(app fs.FS) (*ui.CompositeFS, error) {
	return ui.NewCompositeFS(
		ui.Layer{Name: "pkg/view/ui", FS: ui.TemplatesFS()},
		ui.Layer{Name: "pkg/builder/editor", FS: editor.TemplatesFS()},
		ui.Layer{Name: "app", FS: app},
	)
}

// Loader 装配磁盘模板与构建器自带片段，供页面真实渲染与字段检查使用。
func Loader() (*jet.FSLoader, error) {
	source, err := Source(os.DirFS(SourceDir()))
	if err != nil {
		return nil, err
	}
	loader := jet.NewFSLoader(source, source.Keys())
	for _, name := range core.OwnedTemplateNames() {
		text, _ := core.OwnedTemplate(name)
		if err := loader.AddInline(name+".jet", []byte(text)); err != nil {
			return nil, err
		}
	}
	return loader, nil
}

// FragmentSet 装配独立邮件和导航片段，与页面加载器分开检查其字段契约。
func FragmentSet() (*engine.Set, error) {
	source := os.DirFS(filepath.Join(SourceDir(), "fragments"))
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jet") {
			names = append(names, e.Name())
		}
	}
	return jet.NewJetSetFromLoader(jet.NewFSLoader(source, names), false, []string{"", ".jet"}), nil
}
