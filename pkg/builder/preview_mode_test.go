package builder

import (
	"context"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
)

func TestSimulatedVisitorAssetsOnlyInReadOnlyPreview(t *testing.T) {
	set, sources := crosscheckSet(t), realUISources(t)
	t.Run("动态预览具有完整模拟依赖", func(t *testing.T) {
		account := probeNode("account", "core.userForms", `{"mode":"login"}`)
		page := crosscheckCompile(t, set, []*core.Node{account}, WithCompileMode(CompileModePreview), WithUISources(sources))
		doc := renderOrFatal(t, page)
		previous := -1
		for _, file := range []string{"site-preview.js", "site-data.js", "request.js", "native-form.js", "site-user.js"} {
			src := sources[file]
			position := strings.Index(doc, src)
			if src == "" || position <= previous || strings.Count(doc, src) != 1 {
				t.Fatalf("只读预览的 %s 必须按序且唯一加载", file)
			}
			previous = position
		}
	})
	t.Run("纯展示预览不加载模拟基座", func(t *testing.T) {
		heading := probeNode("title", "core.heading", `{"text":"标题"}`)
		page := crosscheckCompile(t, set, []*core.Node{heading}, WithCompileMode(CompileModePreview), WithUISources(sources))
		doc := renderOrFatal(t, page)
		for _, file := range []string{"site-preview.js", "request.js", "native-form.js"} {
			if strings.Contains(doc, sources[file]) {
				t.Fatalf("纯展示预览不应带入 %s", file)
			}
		}
	})
}

func TestPreviewReadOnlyFactDoesNotEnterPublishedDocument(t *testing.T) {
	page := incompletePreviewPage()
	page.Root[0].Children = page.Root[0].Children[1:2]
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	const marker = `<meta name="site-preview-mode" content="readonly">`
	for _, mode := range []CompileMode{CompileModePreview, CompileModePublish} {
		compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(mode), WithTrackSource("auditTrackingCall();"), WithContext(source.WithPreviewState(context.Background(), source.PreviewSuccess)))
		if err != nil {
			t.Fatal(err)
		}
		html, err := RenderDocument(compiled)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(html, "auditTrackingCall();") != (mode == CompileModePublish) {
			t.Fatalf("用途%s统计采集隔离失败", mode)
		}
		if strings.Contains(html, `<meta name="site-preview-state" content="success">`) != (mode == CompileModePreview) {
			t.Fatalf("发布不能携带模拟状态: %s", mode)
		}
		if strings.Contains(html, marker) != (mode == CompileModePreview) || strings.Contains(html, `class="sky-preview-notice"`) != (mode == CompileModePreview) {
			t.Fatalf("用途%s只读标记不一致", mode)
		}
	}
}
