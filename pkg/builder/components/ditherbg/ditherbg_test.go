package ditherbg

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestAtomContractAndPresets(t *testing.T) {
	validJSON := `{"preset":"wings","style":"ascii","tone":"olive","density":"fine","speed":"calm","minHeight":"lg","showToggle":true,"caption":"kilnea"}`
	if err := Widget.Validate(&core.Node{ID: "n1", Type: Type, Props: []byte(validJSON)}, map[string]bool{}); err != nil {
		t.Fatalf("Validate valid props: %v", err)
	}
	if err := Widget.Validate(&core.Node{ID: "n2", Type: Type, Props: []byte(`{"preset":"invalid"}`)}, map[string]bool{}); err == nil {
		t.Fatal("无效 preset 应被拒绝")
	}
	if err := Widget.Validate(&core.Node{ID: "n3", Type: Type, Props: []byte(`{}`), Children: []*core.Node{{ID: "c1", Type: "core.text"}}}, map[string]bool{}); err == nil {
		t.Fatal("原子组件不应接受子节点")
	}
	var b core.CSSBuckets
	CompileCSS("n1", &Props{Tone: "olive", MinHeight: "lg"}, &b)
	css := b.String()
	if !strings.Contains(css, "560px") || !strings.Contains(css, "var(--sky-c-") {
		t.Fatalf("CSS 缺少预期高度或令牌兜底: %s", css)
	}
	v := BuildView(&Props{Preset: "contour", Style: "dither", Caption: "kilnea.com"})
	if v.Preset != "contour" || v.Style != "dither" || !v.HasCopy {
		t.Fatalf("BuildView 结果不符合预期: %+v", v)
	}
}
