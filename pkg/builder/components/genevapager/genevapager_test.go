package genevapager

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	node := &core.Node{
		ID:    "n1",
		Type:  Type,
		Props: []byte(`{"items":[{"title":"卡1"},{"title":"卡2"}]}`),
	}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Items: []Item{{Title: "卡1"}, {Title: "卡2"}}}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-surface, #fff)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Items: []Item{{Title: "卡1"}, {Title: "卡2"}}})
	if v.TotalText != "02" {
		t.Fatalf("TotalText = %q, want 02", v.TotalText)
	}
}
