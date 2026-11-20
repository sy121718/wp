package builder

import (
	"strings"
	"testing"
)

func TestThemeVarsSurfaceTiers(t *testing.T) {
	s := DefaultThemeSettings()
	s.Surface.Radius = "10px"
	s.Surface.BorderWidth = "2px"
	s.Surface.Shadow = "lg"
	css := ThemeVarsCSS(s)
	for _, want := range []string{
		"--sky-radius-sm: 5px", "--sky-radius-md: 7.5px",
		"--sky-radius-lg: 10px", "--sky-radius-xl: 15px",
		"--sky-border-width: 2px",
		"--sky-shadow: 0 10px 28px rgba(0,0,0,0.16)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("缺少 %q\n%s", want, css)
		}
	}
	// c-border 只应出现一次
	if n := strings.Count(css, "--sky-c-border:"); n != 1 {
		t.Errorf("--sky-c-border 出现 %d 次，应恰好 1 次", n)
	}
}
