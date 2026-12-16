package builder

import (
	"strings"
	"testing"
)

func TestThemeViewTransitionsCSSPresets(t *testing.T) {
	if got := (&ThemeSettings{}).ViewTransitionsCSS(); got != "" {
		t.Fatalf("默认未开启不应输出转场 CSS，实际: %q", got)
	}
	if got := (&ThemeSettings{Motion: ThemeMotion{ViewTransitions: boolPtr(true), ViewTransitionStyle: "off"}}).ViewTransitionsCSS(); got != "" {
		t.Fatalf("显式 off 不应输出转场 CSS，实际: %q", got)
	}
	if got := (&ThemeSettings{Motion: ThemeMotion{ViewTransitions: boolPtr(true)}}).ViewTransitionsCSS(); !strings.Contains(got, "@view-transition") {
		t.Fatalf("开启 ViewTransitions 应包含 @view-transition，实际: %q", got)
	}
	for _, tc := range []struct {
		style string
		want  string
	}{
		{"fade", "animation-duration: 0.32s"},
		{"wipe-left", "sky-vt-wipe-new"},
		{"clip-reveal", "sky-vt-clip-new"},
		{"scale-fade", "sky-vt-scale-new"},
	} {
		ts := &ThemeSettings{Motion: ThemeMotion{ViewTransitionStyle: tc.style}}
		if err := ValidateThemeSettings(ts); err != nil {
			t.Fatalf("预设 %q 校验失败: %v", tc.style, err)
		}
		css := ts.ViewTransitionsCSS()
		if !strings.Contains(css, "@view-transition") || !strings.Contains(css, tc.want) {
			t.Errorf("预设 %q CSS 缺少 %q:\n%s", tc.style, tc.want, css)
		}
	}
	if err := ValidateThemeSettings(&ThemeSettings{Motion: ThemeMotion{ViewTransitionStyle: "bad-style"}}); err == nil {
		t.Fatal("非法转场预设应被拦截")
	}
}
