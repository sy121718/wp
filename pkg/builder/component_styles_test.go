package builder

import (
	"go_wp/pkg/builder/components/cardstack"
	"go_wp/pkg/builder/components/ditherbg"
	"go_wp/pkg/builder/components/gallery"
	"go_wp/pkg/builder/components/glassmetrics"
	"go_wp/pkg/builder/components/nav"
	"go_wp/pkg/builder/core"
	"strings"
	"testing"
)

func TestComponentStyleBranches(t *testing.T) {
	check := func(b *core.CSSBuckets, want ...string) {
		t.Helper()
		if err := b.Err(); err != nil {
			t.Fatal(err)
		}
		css := b.String()
		for _, s := range want {
			if !strings.Contains(css, s) {
				t.Errorf("样式缺少 %s", s)
			}
		}
	}
	for _, mode := range []string{"grid", "carousel"} {
		for _, hover := range []gallery.Hover{{}, {Scale: "1.05", Duration: "429ms", Overlay: "dark"}} {
			b := core.NewCSSBuckets()
			gallery.CompileCSS("album", &gallery.Props{Mode: mode, Hover: hover}, b)
			check(b, core.NodeClass("album"))
			if mode == "carousel" {
				check(b, ".gallery-track", "scroll-snap-type")
			} else {
				check(b, "grid-template-columns")
			}
			if hover.Scale != "" {
				check(b, "429ms", "scale(1.05)")
			} else if strings.Contains(b.String(), ".gi:hover") {
				t.Error("无悬停配置却输出缩放")
			}
		}
	}
	b := core.NewCSSBuckets()
	cardstack.CompileCSS(&core.Node{ID: "deck"}, &cardstack.Props{Trigger: "deck", DeckDuration: 570}, 3, b)
	check(b, "570ms", ":nth-child(3)")
	ditherbg.CompileCSS("grain", &ditherbg.Props{}, b)
	check(b, ".sky-dbg-pill:not(.is-active):hover", ".sky-dbg-pill:not(.is-active):active")
	glassmetrics.CompileCSS("metric", &glassmetrics.Props{}, b)
	check(b, ".sky-gm-caption", "767px")
	nav.CompileCSS("nav", &nav.Props{ShowThemeToggle: true}, b)
	check(b, "."+core.NodeClass("nav")+" .sky-nav-theme-toggle")
}

func TestStyleErrorStopsNodeOutput(t *testing.T) {
	b := core.NewCSSBuckets()
	if err := core.ApplyComponentCSS(b, ".bad", ".unscoped { color: red; }"); err == nil {
		t.Fatal("接受未限定作用域的选择器")
	}
	_, err := NodeViewOf(probeNode("test", "core.heading", `{"text":"标题"}`), true, &core.RenderContext{CSS: b})
	if err == nil || !strings.Contains(err.Error(), b.Err().Error()) {
		t.Fatalf("样式错误未在输出前阻断: %v", err)
	}
}
