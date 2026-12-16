package builder

import (
	"strings"
	"testing"
)

func TestThemeDarkModeAndFontsAndScale(t *testing.T) {
	theme := &ThemeSettings{}
	theme.Colors.Primary = "#2563eb"
	theme.Colors.Background = "#ffffff"
	theme.Colors.Surface = "#ffffff"
	theme.Colors.Text = "#111827"
	theme.Colors.ColorSchemeMode = "auto"
	theme.Typography.Scale = "1.25"
	theme.Typography.CustomFonts = []ThemeCustomFont{{Family: "Inter", URL: "/storage/fonts/inter.woff2", Weight: "400"}}
	if err := ValidateThemeSettings(theme); err != nil {
		t.Fatalf("合法主题校验失败: %v", err)
	}
	css := ThemeVarsCSS(theme)
	for _, want := range []string{
		"@media (prefers-color-scheme: dark)",
		`:root[data-theme="dark"]`,
		"@font-face{font-family:\"Inter\"",
		"font-display:swap",
		"--sky-fs-lg: clamp(",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("主题输出缺少 %q:\n%s", want, css)
		}
	}
	theme.Typography.Body.FontFamily = "Inter, sans-serif"
	links := ThemeFontPreloadLinks(theme)
	for _, want := range []string{`rel="preload"`, `as="font"`, `type="font/woff2"`, `crossorigin`, `/storage/fonts/inter.woff2`} {
		if !strings.Contains(links, want) {
			t.Errorf("主字体 preload 缺少 %q: %s", want, links)
		}
	}
	bad := &ThemeSettings{}
	bad.Typography.CustomFonts = []ThemeCustomFont{{Family: "Inter", URL: "https://evil.test/font.woff2"}}
	// 绝对 URL 可以由 core.IsSafeURL 通过，但字体必须是 .woff2 本地路径；对注入字符必须拒绝。
	bad.Typography.Body.FontFamily = `Inter"; background:url(evil)`
	if err := ValidateThemeSettings(bad); err == nil {
		t.Fatal("含注入字符的字体族应被拒绝")
	}
}
