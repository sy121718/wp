package builder

import (
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
	"testing"

	"go_wp/internal/templates"
)

func TestCompileNodeFragmentReturnsHTMLAndNodeStyle(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("component set: %v", err)
	}
	node, _ := json.Marshal(map[string]any{
		"id": "h1", "type": "core.heading", "props": map[string]any{"text": "局部节点", "tag": "h2"},
	})
	html, css, err := CompileNodeFragment(node, WithComponentSet(set), WithLanguage("zh-CN"))
	if err != nil {
		t.Fatalf("CompileNodeFragment: %v", err)
	}
	if !strings.Contains(html, "局部节点") || strings.Contains(html, "<main") {
		t.Fatalf("片段应只含目标节点且不带页面壳: %s", html)
	}
	if !strings.Contains(css, ".sky-c-h1") {
		t.Fatalf("应返回该节点增量样式，实际 %q", css)
	}
}
