package card

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestCardTiltGlareAndCornerPeel(t *testing.T) {
	p := &Props{Title: "测试卡", TiltGlare: true, CornerPeel: true}
	b := &core.CSSBuckets{}
	CompileCSS("c1", p, b)
	css := b.String()
	for _, want := range []string{
		"--sky-rx: 0deg;",
		"--sky-ry: 0deg;",
		"rotateX(var(--sky-rx)) rotateY(var(--sky-ry))",
		"is-tilting",
		"border-radius: 6px 0 0 0;",
		"width: 34px;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("卡片新特效 CSS 缺少 %q:\n%s", want, css)
		}
	}
	v := BuildView(p, nil)
	attrs, _ := v.DeclareFeatures()
	if len(attrs) != 1 || attrs[0] != "data-card-tilt" {
		t.Errorf("TiltGlare 应声明 data-card-tilt，实际: %v", attrs)
	}
}
