package templates

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/view/jet"
)

// 适配层：应用装配的模板源与逻辑键留在 internal/templates，
// 引擎、作用域、显示函数与失败接线在 pkg/view/jet。

//go:embed all:admin all:workbench all:site
var appTemplatesFS embed.FS

// NewJetHTMLRender 用应用装配的模板源构造渲染器。
//
// 开发模式走磁盘目录；release 使用生产 embed loader（缺依赖时明确报错，不静默空渲染）。
func NewJetHTMLRender(viewDir string, isDev bool) *jet.HTMLRender {
	var source fs.FS = appTemplatesFS
	if isDev {
		source = os.DirFS(resolveDevViewDir(viewDir))
	}
	loader, err := newPageLoader(source)
	if err != nil {
		// 装配错误不能退到另一套模板，否则同名业务文件会冒充公共控件。
		panic(fmt.Errorf("装配应用模板失败: %w", err))
	}
	return jet.NewJetHTMLRenderWithSource(jet.Source{ReleaseLoader: loader}, isDev)
}

// resolveDevViewDir 让测试进程从任意包目录启动时也能找到仓库内的模板源。
// 仅当调用方给的路径不存在时按当前目录向上查找 internal/templates；生产根目录存在时行为不变。
func resolveDevViewDir(viewDir string) string {
	if _, err := os.Stat(viewDir); err == nil {
		return viewDir
	}
	dir, err := os.Getwd()
	if err != nil {
		return viewDir
	}
	for i := 0; i < 8; i++ {
		candidate := filepath.Join(dir, "internal", "templates")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return viewDir
}

var (
	FailedRenderMiddleware  = jet.FailedRenderMiddleware
	AsTemplateRenderError   = jet.AsTemplateRenderError
	NewJetHTMLRenderWithSet = jet.NewJetHTMLRenderWithSet
	TranslateFunc           = jet.TranslateFunc
	LanguageOptions         = jet.LanguageOptions
)

// newPageLoader 让磁盘和嵌入模板经过相同的冲突检查和组件注册。
func newPageLoader(source fs.FS) (*jet.FSLoader, error) {
	composite, err := newUICompositeFS(source)
	if err != nil {
		return nil, err
	}
	files := composite.files
	return withOwnedTemplates(jet.NewFSLoader(composite, files))
}

// withOwnedTemplates 把构建器自带模板按 <name>.html 登记到渲染器，同名即拒绝装配。
func withOwnedTemplates(loader *jet.FSLoader) (*jet.FSLoader, error) {
	for _, name := range core.OwnedTemplateNames() {
		src, _ := core.OwnedTemplate(name)
		if err := loader.AddInline(name+".html", []byte(src)); err != nil {
			return nil, err
		}
	}
	return loader, nil
}
