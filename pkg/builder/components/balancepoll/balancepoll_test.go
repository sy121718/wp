package balancepoll

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	node := &core.Node{
		ID:    "n1",
		Type:  Type,
		Props: []byte(`{"question":"Q","leftLabel":"A","rightLabel":"B","leftVotes":60,"rightVotes":40}`),
	}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	bad := &core.Node{
		ID:       "n2",
		Type:     Type,
		Props:    []byte(`{"leftLabel":"A","rightLabel":"B"}`),
		Children: []*core.Node{{ID: "c1", Type: "core.text"}},
	}
	if err := Widget.Validate(bad, map[string]bool{}); err == nil {
		t.Fatal("原子组件不应接受子节点")
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Question: "Q", LeftLabel: "A", RightLabel: "B", LeftVotes: 60, RightVotes: 40}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-surface, #fff)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Question: "Q", LeftLabel: "A", RightLabel: "B", LeftVotes: 60, RightVotes: 40})
	if v.LeftPct != 60 || v.RightPct != 40 {
		t.Fatalf("LeftPct/RightPct = %d/%d, want 60/40", v.LeftPct, v.RightPct)
	}
}
