package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestThemeAccentFontAndScrollProgress(t *testing.T) {
	// 默认空值零产出
	empty := &ThemeSettings{}
	if empty.ScrollProgressEnabled() || empty.ScrollProgressCSS() != "" {
		t.Fatalf("default theme should not enable scroll progress")
	}

	th := &ThemeSettings{
		Typography: ThemeTypography{
			Accent: `"Caveat", cursive`,
		},
		Motion: ThemeMotion{
			ScrollProgress: "top-bar",
		},
	}
	if err := ValidateThemeSettings(th); err != nil {
		t.Fatalf("theme should be valid: %v", err)
	}
	vars := ThemeVarsCSS(th)
	if !strings.Contains(vars, `--sky-accent-font: "Caveat", cursive`) {
		t.Fatalf("expected --sky-accent-font in theme vars, got:\n%s", vars)
	}

	page := &Page{
		Settings: PageSettings{
			Layout: PageLayout{Mode: LayoutFull, MainLandmark: true},
			Theme:  th,
		},
		Root: []*core.Node{},
	}
	compiled, err := Compile(page, WithThemeSettings(th), WithComponentSet(mustComponentSet(t)))
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if !strings.Contains(compiled.HTML, `class="sky-scroll-progress"`) {
		t.Fatalf("expected sky-scroll-progress element in compiled HTML")
	}
	if !strings.Contains(compiled.CSS, "animation-timeline:scroll(root)") {
		t.Fatalf("expected scroll-driven progress CSS in compiled CSS")
	}

	// 非法 scrollProgress 拒绝
	bad := &ThemeSettings{Motion: ThemeMotion{ScrollProgress: "weird"}}
	if err := ValidateThemeSettings(bad); err == nil {
		t.Fatalf("expected invalid scrollProgress to fail")
	}
}
