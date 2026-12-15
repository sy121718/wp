package builder

import (
	"strings"
	"testing"
)

func TestValidateThemeSettingsRejectsButtonInjection(t *testing.T) {
	payload := "red;}</style><script>alert(1)</script>"
	cases := []struct {
		name   string
		button ThemeButton
	}{
		{"borderWidth", ThemeButton{BorderWidth: payload}},
		{"borderStyle", ThemeButton{BorderStyle: payload}},
		{"borderColor", ThemeButton{BorderColor: payload}},
		{"shadow", ThemeButton{Shadow: payload}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := ValidateThemeSettings(&ThemeSettings{Button: c.button}); err == nil {
				t.Fatalf("按钮 %s 注入值应被拒绝", c.name)
			}
		})
	}
}

func TestValidatePageRejectsThemeButtonInjection(t *testing.T) {
	payload := "red;}</style><script>alert(1)</script>"
	p := &Page{
		Settings: PageSettings{
			Layout: PageLayout{Mode: LayoutFull},
			Theme:  &ThemeSettings{Button: ThemeButton{Shadow: payload}},
		},
	}
	if err := ValidatePage(p); err == nil {
		t.Fatal("页面 Settings.Theme 内的注入值必须被 ValidatePage 拒绝")
	}
	p.Settings.Theme = nil
	p.Settings.ThemeOverride = &ThemeSettings{Button: ThemeButton{BorderColor: payload}}
	if err := ValidatePage(p); err == nil {
		t.Fatal("页面 Settings.ThemeOverride 内的注入值必须被 ValidatePage 拒绝")
	}
}

func TestThemeVarsCSSNeverEmitsClosingStyleTag(t *testing.T) {
	payload := "red;}</style><script>alert(1)</script>"
	theme := &ThemeSettings{
		Colors: ThemeColors{Primary: payload},
		Button: ThemeButton{
			BorderWidth: payload, BorderStyle: payload,
			BorderColor: payload, Shadow: payload,
		},
		Surface: ThemeSurface{Shadow: payload},
		Motion:  ThemeMotion{TransitionDuration: payload, Easing: payload},
	}
	css := ThemeVarsCSS(theme)
	if strings.Contains(strings.ToLower(css), "</style") || strings.Contains(css, "<script") {
		t.Fatalf("ThemeVarsCSS 不得输出可闭合 style 的脏值:\n%s", css)
	}
}

func TestThemeVarsTransitionDurationUnit(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"200ms", "--sky-tr-duration: 200ms"},
		{"300ms", "--sky-tr-duration: 300ms"},
		{"0.3s", "--sky-tr-duration: 0.3s"},
		{"200", "--sky-tr-duration: 200ms"},
	}
	for _, c := range cases {
		css := ThemeVarsCSS(&ThemeSettings{Motion: ThemeMotion{TransitionDuration: c.in}})
		if !strings.Contains(css, c.want) {
			t.Errorf("TransitionDuration=%q 期望包含 %q，实际:\n%s", c.in, c.want, css)
		}
		if strings.Contains(css, "msms") {
			t.Errorf("TransitionDuration=%q 产出重复单位:\n%s", c.in, css)
		}
	}
}

func TestThemeVarsKeepsExpandedShadowPreset(t *testing.T) {
	css := ThemeVarsCSS(&ThemeSettings{Surface: ThemeSurface{Shadow: "md"}})
	if !strings.Contains(css, "--sky-shadow: 0 4px 12px rgba(0,0,0,0.12)") {
		t.Fatalf("合法多段阴影不应被防御性过滤丢弃:\n%s", css)
	}
}
