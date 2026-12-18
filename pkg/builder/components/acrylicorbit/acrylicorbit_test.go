package acrylicorbit

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	node := &core.Node{
		ID:    "n1",
		Type:  Type,
		Props: []byte(`{"items":[{"title":"卡1"},{"title":"卡2"}],"blur":14}`),
	}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Items: []Item{{Title: "卡1"}, {Title: "卡2"}}, Blur: 14}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-text, #111827)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Items: []Item{{Title: "卡1"}, {Title: "卡2"}}})
	if v.Items[0].Slot != 0 || v.Items[1].Slot != 1 {
		t.Fatalf("Slots = %+v", v.Items)
	}
}
