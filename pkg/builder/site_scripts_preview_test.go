package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
)

func TestPreviewReadOnlyStripsSiteCustomScripts(t *testing.T) {
	page := &Page{Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}}}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	const head = `<script>window.__siteHeadScript = 1;</script>`
	const body = `<script>window.__siteBodyScript = 1;</script>`
	for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
		compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(mode), WithHeadScripts(head), WithBodyScripts(body))
		if err != nil {
			t.Fatalf("编译失败（mode=%v）: %v", mode, err)
		}
		html, err := RenderDocument(compiled)
		if err != nil {
			t.Fatalf("渲染失败（mode=%v）: %v", mode, err)
		}
		wantPresent := mode == CompileModePublish
		if strings.Contains(html, "__siteHeadScript") != wantPresent {
			t.Errorf("mode=%v 的 Head 自定义脚本输出不符合预期（wantPresent=%v）", mode, wantPresent)
		}
		if strings.Contains(html, "__siteBodyScript") != wantPresent {
			t.Errorf("mode=%v 的 Body 自定义脚本输出不符合预期（wantPresent=%v）", mode, wantPresent)
		}
	}
}
