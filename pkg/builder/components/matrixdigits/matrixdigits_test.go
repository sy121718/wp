package matrixdigits

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	node := &core.Node{
		ID:    "n1",
		Type:  Type,
		Props: []byte(`{"readings":"99.9%\n18MS","caption":"指标"}`),
	}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Readings: "99.9%"}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-success, #22c55e)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Readings: "99.9%"})
	if len(v.Glyphs) != 5 || len(v.Glyphs[0].Dots) != 35 {
		t.Fatalf("Glyphs = %+v", v.Glyphs)
	}
}
