package builder

import (
	"strings"
	"testing"
)

// 端到端：改「全局圆角 / 边框宽 / 默认阴影」后，产物 CSS 里组件引用的变量必须随之变化。
func TestSurfaceSettingsReachComponentCSS(t *testing.T) {
	base := DefaultThemeSettings()
	before := ThemeVarsCSS(base)

	changed := DefaultThemeSettings()
	changed.Surface.Radius = "16px"
	changed.Surface.BorderWidth = "3px"
	changed.Surface.Shadow = "xl"
	after := ThemeVarsCSS(changed)

	if before == after {
		t.Fatal("改了表面设置但主题变量完全没变")
	}
	for _, want := range []string{
		"--sky-radius-lg: 16px",
		"--sky-radius-sm: 8px",
		"--sky-border-width: 3px",
		"--sky-shadow: 0 20px 48px rgba(0,0,0,0.2)",
	} {
		if !strings.Contains(after, want) {
			t.Errorf("改设置后缺少 %q", want)
		}
	}
	// 组件引用的令牌必须有值可读，否则仍走 fallback
	for _, token := range []string{"--sky-radius-sm:", "--sky-radius-md:", "--sky-radius-lg:", "--sky-radius-xl:", "--sky-border-width:", "--sky-shadow-sm:", "--sky-shadow-xl:"} {
		if !strings.Contains(after, token) {
			t.Errorf("组件引用 %s 但主题没输出", token)
		}
	}
}
