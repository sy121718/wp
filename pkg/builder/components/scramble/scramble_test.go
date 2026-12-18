package scramble

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	node := &core.Node{
		ID:    "n1",
		Type:  Type,
		Props: []byte(`{"phrases":"第一句\n第二句","tag":"h2","speedMs":700,"intervalMs":2500,"loop":true}`),
	}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Phrases: "第一句\n第二句"}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-text, #111827)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Phrases: "第一句\n第二句", Tag: "h1"})
	if v.Tag != "h1" || v.Initial != "第一句" {
		t.Fatalf("View = %+v", v)
	}
}
