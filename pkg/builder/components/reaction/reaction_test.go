package reaction

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	node := &core.Node{
		ID:    "n1",
		Type:  Type,
		Props: []byte(`{"items":[{"emoji":"👏","label":"赞赏","count":10}]}`),
	}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Items: []Item{{Emoji: "👏", Label: "赞赏", Count: 10}}}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-surface, #fff)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Items: []Item{{Emoji: "👏", Label: "赞赏", Count: 10}}, ShowTotal: true})
	if v.TotalCount != 10 {
		t.Fatalf("TotalCount = %d, want 10", v.TotalCount)
	}
}
