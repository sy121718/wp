package avatarstack

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	node := &core.Node{
		ID:    "n1",
		Type:  Type,
		Props: []byte(`{"items":[{"name":"林晓"}],"extraCount":5,"caption":"8 人正在查看"}`),
	}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Items: []Item{{Name: "林晓"}}}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-surface, #fff)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Items: []Item{{Name: "林晓"}}, ExtraCount: 5})
	if len(v.Items) != 1 || v.Items[0].Initials != "林" {
		t.Fatalf("Items = %+v", v.Items)
	}
}
