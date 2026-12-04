package workbenchhttp

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
)

// injectEditorBridge 给浏览器夹具复用生产桥接渲染，模板错误直接使夹具失败。
func injectEditorBridge(markup string, tr func(string, string) string) string {
	out, err := renderEditorBridge(markup, tr)
	if err != nil {
		panic(err)
	}
	return out
}

func editorBridgeScriptTag(script string) string {
	out, err := templates.RenderFragment("workbench_editor_bridge", script)
	if err != nil {
		panic(err)
	}
	return out
}

func TestRenderEditorBridgeInsertsBeforeBodyEnd(t *testing.T) {
	tr := func(_, fallback string) string { return fallback }
	const fragment = `<div>片段</div>`
	if out, err := renderEditorBridge(fragment, tr); err != nil || out != fragment {
		t.Fatalf("预览片段应保持原样，得到 %q，错误 %v", out, err)
	}
	const prefix = `<html><body>正文`
	const suffix = `</BODY></html>`
	out, err := renderEditorBridge(prefix+suffix, tr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, prefix+`<script>`) || !strings.HasSuffix(out, `</script>`+suffix) {
		t.Fatal("桥脚本应在正文闭合之前原样输出")
	}
}
