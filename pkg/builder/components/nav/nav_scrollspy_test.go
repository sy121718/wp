package nav

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestNavScrollSpyAndPillActiveStyle(t *testing.T) {
	p := &Props{
		Items:       []Item{{Label: "首页", URL: "#home"}, {Label: "关于", URL: "#about"}},
		ScrollSpy:   true,
		ActiveStyle: "pill",
	}
	v := BuildView(p)
	if !v.ScrollSpy {
		t.Fatalf("expected ScrollSpy true")
	}
	attrs, _ := v.DeclareFeatures()
	found := false
	for _, a := range attrs {
		if a == "data-nav-scrollspy" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected data-nav-scrollspy feature, got %v", attrs)
	}
	b := core.NewCSSBuckets()
	CompileCSS("nav-spy", p, b)
	css := b.LayeredCSS()
	if !strings.Contains(css, "is-spy-active") || !strings.Contains(css, "--sky-radius-pill") {
		t.Fatalf("expected spy active and pill CSS, got:\n%s", css)
	}

	// 默认不开启时不应产生 data-nav-scrollspy 特征
	vDef := BuildView(&Props{Items: []Item{{Label: "首页", URL: "/"}}})
	defAttrs, _ := vDef.DeclareFeatures()
	for _, a := range defAttrs {
		if a == "data-nav-scrollspy" {
			t.Fatalf("default nav should not declare data-nav-scrollspy")
		}
	}
}
