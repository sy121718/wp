package button

import (
	"bytes"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestButtonMotionMigration(t *testing.T) {
	for _, tc := range []struct{ name, raw, effect, y string }{
		{"迁移旧值", `{"magnetic":true,"hoverLift":"-2px","advanced":{"interaction":{"hoverEffect":"shadow"}}}`, "magnet", "-2px"},
		{"显式关闭", `{"magnetic":true,"hoverLift":"-2px","hoverTranslateY":"","advanced":{"interaction":{"pointerEffect":""}}}`, "", ""},
		{"新值优先", `{"magnetic":true,"hoverLift":"-2px","hoverTranslateY":"-5px","advanced":{"interaction":{"pointerEffect":"tilt"}}}`, "tilt", "-5px"},
		{"旧开关关闭", `{"magnetic":false}`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := &core.Node{Type: Type, ID: "btn", Props: json.RawMessage(tc.raw)}
			if err := core.ApplyNodeDefaults(n); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(n.Props, []byte(`"magnetic"`)) || bytes.Contains(n.Props, []byte(`"hoverLift"`)) {
				t.Fatalf("仍有旧字段: %s", n.Props)
			}
			for _, input := range []json.RawMessage{json.RawMessage(tc.raw), n.Props} {
				p, err := core.DecodeProps[Props](input)
				if err != nil {
					t.Fatal(err)
				}
				if p.Advanced.Interaction.PointerEffect != tc.effect || p.HoverTranslateY != tc.y || strings.Contains(tc.raw, "shadow") && p.Advanced.Interaction.HoverEffect != "shadow" {
					t.Fatalf("字段迁移异常: %s", input)
				}
			}
			before := bytes.Clone(n.Props)
			if err := core.ApplyNodeDefaults(n); err != nil || !bytes.Equal(n.Props, before) {
				t.Fatalf("重复读取改变草稿: %s, %v", n.Props, err)
			}
		})
	}
	if _, err := core.DecodeProps[Props](json.RawMessage(`{"magnetic":"true"}`)); err == nil {
		t.Fatal("没有拒绝非法开关")
	}
}

func TestButtonPressMotion(t *testing.T) {
	p := &Props{PressEffect: "jelly", HoverTranslateY: "-4px", TransitionDelay: "100ms"}
	css := buttonCSSFor(p)
	for _, want := range []string{"scale: 1.05 0.91", "transform: translate(0, -4px)", "transition-delay: 100ms, 0ms", "prefers-reduced-motion: reduce"} {
		if !strings.Contains(css, want) {
			t.Fatalf("缺少 %q: %s", want, css)
		}
	}
	p.Advanced.Interaction.ActiveEffect = "press"
	if css = buttonCSSFor(p); strings.Contains(css, "1.05 0.91") || !strings.Contains(css, "scale(0.96)") {
		t.Fatalf("公共按压反馈没有独占生效: %s", css)
	}
}
