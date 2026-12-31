package builder

import (
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"
)

func TestThemeMotionCascadeOnRecompile(t *testing.T) {
	const doc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"title","type":"core.heading","props":{"text":"标题","tag":"h2"}},{"id":"cta","type":"core.button","props":{"text":"立即查看","action":"internal","value":"/go","advanced":{"interaction":{"hoverEffect":"skew"}}}},{"id":"custom","type":"core.heading","props":{"text":"作者","tag":"h2","advanced":{"interaction":{"entrance":"bounce-in"}}}}]}`
	page, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	cache := NewMemoryNodeCache(64)
	compile := func(theme *ThemeSettings) string {
		t.Helper()
		c, e := Compile(page, WithComponentSet(set), WithThemeSettings(theme), WithNodeCache(cache))
		if e != nil {
			t.Fatal(e)
		}
		return c.CSS
	}
	base := &ThemeSettings{Motion: ThemeMotion{Profile: "natural", DefaultActive: "press", ScrollProgress: "top-bar"}}
	override := &ThemeSettings{Motion: ThemeMotion{Profile: "elegant", DefaultHover: "lift", ScrollProgress: "off"}}
	merged := MergeThemeSettings(base, override)
	if merged.Motion.DefaultActive != "press" || merged.Motion.ScrollProgress != "off" {
		t.Fatal(merged.Motion)
	}
	first := compile(merged)
	for _, token := range []string{".sky-motion-auto.sky-motion-auto", "animation: none", "sky-mask-in", "sky-bounce-in", "skewX(-4deg)", "scale(0.96)", "entry 3% cover 25%", "animation-timeline: view()"} {
		if !strings.Contains(first, token) {
			t.Errorf("缺少 %q", token)
		}
	}
	if strings.Contains(first, "translateY(-6px)") {
		t.Error("默认悬浮覆盖了手工设置")
	}
	if got := compile(base); !strings.Contains(got, "sky-fade-in-up") || strings.Contains(got, "sky-mask-in") {
		t.Error("风格切换后误用节点缓存")
	}
	if got := compile(merged); got != first {
		t.Error("缓存命中后结果发生变化")
	}
	for _, theme := range []*ThemeSettings{nil, MergeThemeSettings(merged, &ThemeSettings{Motion: ThemeMotion{Profile: "off"}})} {
		got := compile(theme)
		if strings.Contains(got, "animation-timeline: view()") || !strings.Contains(got, "sky-bounce-in") || !strings.Contains(got, "skewX(-4deg)") {
			t.Error("禁用默认值后改变了显式动效")
		}
	}
	after, err := json.Marshal(page)
	if err != nil || string(before) != string(after) {
		t.Fatal("编译回写原文档", err)
	}
}
func TestThemeMotionValidation(t *testing.T) {
	for _, m := range []ThemeMotion{{Profile: "unknown"}, {DefaultEntrance: "fake"}, {DefaultHover: "fake"}, {DefaultActive: "fake"}} {
		if ValidateThemeSettings(&ThemeSettings{Motion: m}) == nil {
			t.Errorf("非法配置未拒绝: %+v", m)
		}
	}
}
