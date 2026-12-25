package button

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestButtonMagnetic(t *testing.T) {
	p := &Props{Text: "立即体验", Action: ActionInternal, Value: "/", Magnetic: true}
	b := &core.CSSBuckets{}
	CompileCSS("b1", p, b)
	css := b.String()
	for _, want := range []string{
		"--sky-mag-x: 0px;",
		"translate: var(--sky-mag-x) var(--sky-mag-y);",
		"is-magnetized",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("按钮磁吸 CSS 缺少 %q", want)
		}
	}
	v, err := BuildView(p, nil, nil)
	if err != nil {
		t.Fatalf("BuildView 失败: %v", err)
	}
	if !strings.Contains(v.Attrs, "data-magnetic") {
		t.Errorf("磁吸按钮应输出 data-magnetic 属性: %s", v.Attrs)
	}
	attrs, _ := v.DeclareFeatures()
	found := false
	for _, a := range attrs {
		if a == "data-magnetic" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("DeclareFeatures 缺少 data-magnetic: %v", attrs)
	}
}
