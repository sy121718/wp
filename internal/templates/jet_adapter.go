package templates

import (
	"fmt"
	"os"
	"path/filepath"

	jetengine "github.com/CloudyKit/jet/v6"
	ginrender "github.com/gin-gonic/gin/render"

	"go_wp/pkg/view/jet"
)

// 适配层：应用装配的模板源与逻辑键留在 internal/templates，
// 引擎、作用域、显示函数与失败接线在 pkg/view/jet。

type RenderScope = jet.RenderScope

type ScopeCarrier = jet.ScopeCarrier

type ScopeWriter = jet.ScopeWriter

type TemplateRenderError = jet.TemplateRenderError

// NewJetHTMLRender 用应用装配的模板源构造渲染器。
//
// 开发模式走磁盘目录；release 使用生产 embed loader（缺依赖时明确报错，不静默空渲染）。
func NewJetHTMLRender(viewDir string, isDev bool) ginrender.HTMLRender {
	var loader *jet.FSLoader
	var err error
	if isDev {
		loader, err = newDevTemplateLoader(resolveDevViewDir(viewDir))
	} else {
		loader, err = newAdminTemplateLoader()
	}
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
	WithRenderScope            = jet.WithRenderScope
	FailedRenderMiddleware     = jet.FailedRenderMiddleware
	AsTemplateRenderError      = jet.AsTemplateRenderError
	NewJetHTMLRenderWithSource = jet.NewJetHTMLRenderWithSource
	NewJetHTMLRenderWithSet    = jet.NewJetHTMLRenderWithSet
	InjectGlobalsForTest       = jet.InjectGlobalsForTest
	TranslateFunc              = jet.TranslateFunc
	LanguageOptions            = jet.LanguageOptions
	PagerOf                    = jet.PagerOf
)

type LanguageOption = jet.LanguageOption

type Source = jet.Source

// 测试与同包辅助需要的内部钩子：把 pkg 层实现按原名称暴露给 internal/templates 的测试。
func injectGlobals(set *jetengine.Set) { jet.InjectGlobalsForTest(set) }

func stringify(v any) string { return jet.Stringify(v) }

func formatTime(raw any) string { return jet.FormatTime(raw) }

func isNil(v any) bool { return jet.IsNil(v) }

type Pager = jet.Pager
