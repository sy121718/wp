package container

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestContainerSpotlightAndScrollDepth(t *testing.T) {
	p := &Props{Tag: "div", Layout: LayoutProps{Engine: EngineGrid, Grid: &GridProps{Columns: ResponsiveInt{Desktop: 3}}}}
	p.StyleEx.Spotlight = true
	p.StyleEx.ScrollDepth = true

	b := &core.CSSBuckets{}
	CompileCSS("g1", p, b)
	css := b.String()
	for _, want := range []string{
		"--sky-spot-x",
		"mask-composite: exclude",
		"animation-timeline: view()",
		"@keyframes sky-depth-slow",
		"@keyframes sky-depth-mid",
		"@keyframes sky-depth-fast",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("容器聚光灯/景深 CSS 缺少 %q:\n%s", want, css)
		}
	}
	v := BuildView(p)
	if !strings.Contains(v.Attrs, "data-spotlight") {
		t.Errorf("Spotlight 应输出 data-spotlight 属性，实际: %s", v.Attrs)
	}
	attrs, _ := v.DeclareFeatures()
	found := false
	for _, a := range attrs {
		if a == "data-spotlight" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("DeclareFeatures 缺少 data-spotlight: %v", attrs)
	}
}
