package card

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestCardCSSRules(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	out := b.String()
	for _, want := range []string{
		".sky-c-t {\n  display: flex;",
		".sky-c-t > img {",
		".sky-c-t > .sky-card-content > .sky-card-title {",
		".sky-c-t > .sky-card-content > .sky-card-text p {",
		".sky-c-t > .sky-card-content > a.sky-card-btn {",
		"background: var(--sky-c-primary, #2563eb)",
		"color: var(--sky-c-text, #111827)",
		"color: var(--sky-c-text-mute, #6b7280)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	if strings.Contains(out, "@container") {
		t.Errorf("容器查询不该出现在基础样式里:\n%s", out)
	}
	if strings.Contains(out, "&") || strings.Contains(out, "{{") {
		t.Errorf("产物里有未替换的作用域前缀或未展开的占位:\n%s", out)
	}
}

func TestCardCSSContainerLayers(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	got := b.ContainerQueryCSS()
	for _, want := range []string{
		"@supports (container-type: inline-size) {\n@layer sky-auto {\n@container (width >= 480px) {",
		"@layer sky-theme {\n@container sky-theme style(--sky-density: compact) {",
		"@layer sky-local {\n@container sky-theme style(--sky-card-layout: horizontal) {",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("容器查询层归属不对，缺少 %q\n%s", want, got)
		}
	}
	if !strings.HasSuffix(got, "\n}") {
		t.Errorf("@supports 守卫未闭合:\n%s", got)
	}
	if strings.Contains(b.String(), "@container") {
		t.Errorf("容器查询不该混进不支持时的基准样式:\n%s", b.String())
	}

	autoIdx := strings.Index(got, "sky-auto {")
	themeIdx := strings.Index(got, "sky-theme {")
	localIdx := strings.Index(got, "sky-local {")
	if !(autoIdx < themeIdx && themeIdx < localIdx) {
		t.Errorf("层序应为 sky-auto < sky-theme < sky-local，实际下标 %d/%d/%d\n%s", autoIdx, themeIdx, localIdx, got)
	}
}
func TestCardCSSContentBoundary(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("scope", &Props{}, &b)
	for _, want := range []string{".sky-c-scope > .sky-card-content {", "min-width: 0", "overflow-wrap: anywhere", "max-width: 100%", "box-sizing: border-box", "min-width: min(200px, 100%)"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("卡片边界缺少 %q", want)
		}
	}
	for _, want := range []string{"--sky-card-media-width: 40%", "--sky-card-media-flex: 1 1 40%", "--sky-card-media-margin: 0", "flex-wrap: wrap"} {
		if got := strings.Count(b.ContainerQueryCSS(), want); got != 3 {
			t.Errorf("三种横排入口应各有 %q，实际 %d", want, got)
		}
	}
	if strings.Contains(b.String(), "overflow: hidden") {
		t.Error("卡片不得用裁切掩盖内容溢出")
	}
}

func TestCardCSSSemanticPalette(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("p1", &Props{Palette: core.PaletteAccent, BadgeText: "推荐", Label: "查看"}, &b)
	css := b.String()
	if !strings.Contains(css, "var(--sky-c-accent, #38bdf8)") {
		t.Errorf("card 未应用 accent 语义色板:\n%s", css)
	}
	var bOverride core.CSSBuckets
	compileCSS("p2", &Props{Palette: core.PaletteAccent, BadgeColor: "#111", ButtonColor: "#222", BadgeText: "推荐", Label: "查看"}, &bOverride)
	if !strings.Contains(bOverride.String(), "#111") || !strings.Contains(bOverride.String(), "#222") {
		t.Errorf("card 显式颜色应覆盖语义色板:\n%s", bOverride.String())
	}
	if err := validateExtra(&Props{Palette: "neon"}, "p3"); err == nil {
		t.Error("card 应拒绝非法语义色板")
	}
}
