package glassmetrics

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	node := &core.Node{
		ID:    "n1",
		Type:  Type,
		Props: []byte(`{"items":[{"title":"响应速度","value":"18ms","delta":"-34%","tone":"up"}],"columns":3,"blur":16}`),
	}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Items: []Item{{Title: "响应速度", Value: "18ms"}}, Columns: 3, Blur: 16}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-text, #111827)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Items: []Item{{Title: "响应速度", Value: "18ms", Tone: "up"}}})
	if len(v.Items) != 1 || v.Items[0].ToneClass != "is-up" {
		t.Fatalf("View = %+v", v)
	}
}
