package templates

import (
	app "go_wp/internal/templates"
	"go_wp/public/test/support/templatefixture"
	"os"
	"testing"
)

// TestMain 保留模板夹具相对路径的基准，不受测试包迁移位置影响。
func TestMain(m *testing.M) {
	if err := os.Chdir(templatefixture.SourceDir()); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

var (
	StaticJS = app.StaticJS
	UICSS    = app.UICSS

	AssetFile       = app.AssetFile
	StaticAssets    = app.StaticAssets
	StaticJSVersion = app.StaticJSVersion

	newUICompositeFS = templatefixture.Source
	appTemplatesFS   = os.DirFS(templatefixture.SourceDir())
)
