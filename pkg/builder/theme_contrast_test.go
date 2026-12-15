package builder

import (
	"strings"
	"testing"
)

func TestContrastRatioAndWarnings(t *testing.T) {
	if got := ContrastRatio("#000000", "#ffffff"); got < 20.9 || got > 21.1 {
		t.Fatalf("黑白对比度应为 21，实际 %.2f", got)
	}
	if got := ContrastRatio("rgb(255,255,255)", "hsl(0, 0%, 0%)"); got < 20.9 {
		t.Fatalf("rgb/hsl 解析失败，实际 %.2f", got)
	}
	theme := &ThemeSettings{}
	theme.Colors.Text = "#cccccc"
	theme.Colors.Background = "#ffffff"
	theme.Colors.Heading = "#111111"
	theme.Button.Color = "#ffffff"
	theme.Button.Background = "#ffff00"
	theme.Typography.Link.Color = "#0000ff"
	warnings := ThemeContrastWarnings(theme)
	if len(warnings) == 0 || !strings.Contains(warnings[0].String(), "text/background") {
		t.Fatalf("应提示正文对比度不足，实际 %+v", warnings)
	}
}

func TestThemeVarsDerivedTokens(t *testing.T) {
	theme := &ThemeSettings{}
	theme.Colors.Primary = "#2563eb"
	theme.Colors.Text = "#111827"
	theme.Colors.Background = "#ffffff"
	theme.Colors.Surface = "#ffffff"
	theme.Colors.Border = "#d1d5db"
	out := ThemeVarsCSS(theme)
	for _, want := range []string{"--sky-c-primary-deep:", "--sky-c-primary-weak:", "--sky-c-on-primary:", "--sky-c-text-muted:", "--sky-c-border-strong:", "--sky-c-bg-soft:", "--sky-space-4: 16px", "--sky-fs-lg: 18px", "--sky-radius-pill: 9999px"} {
		if !strings.Contains(out, want) {
			t.Errorf("主题令牌缺少 %q:\n%s", want, out)
		}
	}
}
