package motionart

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndBuildView(t *testing.T) {
	if err := Widget.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(`{"variant":"orbit","showCard":true}`)}, map[string]bool{}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if err := Widget.Validate(&core.Node{ID: "n2", Type: Type, Props: []byte(`{"variant":"invalid"}`)}, map[string]bool{}); err == nil {
		t.Fatal("非法动效变体应校验失败")
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Variant: "orbit", ShowCard: true}, &b)
	if !strings.Contains(b.String(), "var(--sky-c-primary, #2563eb)") {
		t.Fatalf("CSS 缺少令牌兜底: %s", b.String())
	}
	v := BuildView(&Props{Variant: "newton", Caption: "节拍器"})
	if v.Variant != "newton" || len(v.NewtonIdx) != 5 {
		t.Fatalf("BuildView unexpected: %+v", v)
	}
}
