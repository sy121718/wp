package templates

import (
	app "go_wp/internal/templates"
	"go_wp/pkg/test"
	"go_wp/pkg/view/jet"
	"go_wp/public/test/support/templatefixture"
	"os"
	"strings"
	"testing"
)

// TestMain 保留模板夹具相对路径的基准，不受测试包迁移位置影响。
func TestMain(m *testing.M) {
	if err := os.Chdir(templatefixture.SourceDir()); err != nil {
		panic(err)
	}
	if err := test.InstallNamedRoutePortForPackage("/admin", "../module/*/inbound/http/*_router.go"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

type RenderScope = jet.RenderScope

var (
	StaticJS = app.StaticJS

	EmbeddedStaticFS = app.EmbeddedStaticFS
	NewJetHTMLRender = app.NewJetHTMLRender
	AssetFile        = app.AssetFile
	StaticAssets     = app.StaticAssets

	TranslateFunc          = jet.TranslateFunc
	LanguageOptions        = jet.LanguageOptions
	InjectGlobalsForTest   = jet.InjectGlobalsForTest
	injectGlobals          = jet.InjectGlobalsForTest
	newAdminTemplateLoader = templatefixture.Loader
	fragmentTemplateSet    = templatefixture.FragmentSet
)

func testTemplateLoader() jet.Loader {
	loader, err := templatefixture.Loader()
	if err != nil {
		panic(err)
	}
	return loader
}

// embeddedTemplateKeys 的嵌入覆盖已由原包单元测试校验；此处列出同源磁盘夹具。
func embeddedTemplateKeys(t *testing.T) []string {
	t.Helper()
	source, err := templatefixture.Source(os.DirFS(templatefixture.SourceDir()))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, key := range source.Keys() {
		if strings.HasSuffix(key, ".html") || strings.HasSuffix(key, ".jet") {
			keys = append(keys, key)
		}
	}
	return keys
}
