package builder

import (
	"strings"
	"testing"
)

// 主题的正文字号与行高必须真正落到页面规则，而不是只产出变量。
func TestThemeVarsCSSConsumesBodyTypography(t *testing.T) {
	css := ThemeVarsCSS(&ThemeSettings{Typography: ThemeTypography{
		Heading: ThemeHeadingStyle{FontSize: "40px", FontWeight: "800", Color: "#102030", Spacing: "1px"},
		Body:    ThemeBodyStyle{FontSize: "18px", LineHeight: "1.7"},
	}})
	for _, want := range []string{
		"--sky-heading-size: 40px",
		"--sky-body-size: 18px",
		"--sky-body-line: 1.7",
		"body{font-size:var(--sky-body-size,inherit);line-height:var(--sky-body-line,inherit)}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("主题排版缺少 %q:\n%s", want, css)
		}
	}
}

func TestThemeVarsCSSOmitsUnsetBodyTypography(t *testing.T) {
	css := ThemeVarsCSS(&ThemeSettings{Typography: ThemeTypography{Body: ThemeBodyStyle{FontSize: "18px"}}})
	if !strings.Contains(css, "body{font-size:var(--sky-body-size,inherit)}") || strings.Contains(css, "line-height:var(--sky-body-line") {
		t.Fatalf("只设置字号时不应产出行高规则:\n%s", css)
	}
	empty := ThemeVarsCSS(&ThemeSettings{})
	if strings.Contains(empty, "--sky-body-size") || strings.Contains(empty, "font-size:var(--sky-body-size") {
		t.Fatalf("未设置排版时不应产出正文字号:\n%s", empty)
	}
}
