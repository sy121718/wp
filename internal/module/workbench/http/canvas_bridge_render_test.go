package workbenchhttp

import (
	"strings"
	"testing"
)

// injectEditorBridge 给浏览器夹具复用生产桥接渲染，模板错误直接使夹具失败。
func injectEditorBridge(markup string, tr func(string, string) string) string {
	out, err := renderEditorBridge(markup, tr)
	if err != nil {
		panic(err)
	}
	return out
}

// editorBridgeScriptTag（测试夹具）原样返回已拼好的内联桥片段。
func editorBridgeScriptTag(script string) string { return script }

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
	if !strings.Contains(out, `id="wb-bridge-i18n"`) ||
		!strings.Contains(out, `<link rel="stylesheet" href="/static/css/canvas-chrome.css?v=`) ||
		!strings.Contains(out, `<script src="/static/js/workbench/editor_bridge.js?v=`) {
		t.Fatalf("桥脚本样式、数据块与外链脚本应在正文闭合之前输出: %q", out)
	}
	if strings.Index(out, "editor_bridge.js") > strings.Index(out, suffix) {
		t.Fatalf("桥脚本应插在 </body> 之前: %q", out)
	}
}
