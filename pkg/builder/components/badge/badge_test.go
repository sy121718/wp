package badge

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestValidateExtra(t *testing.T) {
	tests := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空 props 拒绝", &Props{}, true},
		{"有文字合法", &Props{Text: "新品"}, false},
		{"语义色板合法", &Props{Text: "成功", Palette: core.PaletteSuccess}, false},
		{"非法语义色板拒绝", &Props{Text: "异常", Palette: "neon"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExtra(tt.props, "n1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tt.props, err, tt.wantErr)
			}
		})
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(&Props{Text: "限时"})
	if v.Text != "限时" {
		t.Fatalf("BuildView Text=%q, want=限时", v.Text)
	}
}

func TestCompileCSS(t *testing.T) {
	tests := []struct {
		name  string
		props *Props
		wants []string
		not   []string
	}{
		{
			name:  "solid 缺省主色",
			props: &Props{Text: "A", Variant: VariantSolid},
			wants: []string{"background: var(--sky-c-primary, #2563eb)", "color: var(--sky-c-surface, #fff)", "border-radius: var(--sky-radius-pill, 9999px)"},
			not:   []string{"border: 1px", "color-mix"},
		},
		{
			name:  "outline 描边",
			props: &Props{Text: "A", Variant: VariantOutline, Color: "#f00"},
			wants: []string{"border: 1px solid #f00", "color: #f00", "background: transparent"},
		},
		{
			name:  "soft 浅底",
			props: &Props{Text: "A", Variant: VariantSoft, Color: "#0af"},
			wants: []string{"color-mix(in srgb, #0af 12%, transparent)", "color: #0af"},
		},
		{
			name:  "缺省变体为 solid",
			props: &Props{Text: "A"},
			wants: []string{"background: var(--sky-c-primary, #2563eb)", "color: var(--sky-c-surface, #fff)"},
		},
		{
			name:  "语义色板 success 映射令牌",
			props: &Props{Text: "OK", Variant: VariantSoft, Palette: core.PaletteSuccess},
			wants: []string{"color-mix(in srgb, var(--sky-c-success, #16a34a) 12%, transparent)", "color: var(--sky-c-success, #16a34a)"},
		},
		{
			name:  "显式 Color 优先于 Palette",
			props: &Props{Text: "OK", Variant: VariantSolid, Palette: core.PaletteSuccess, Color: "#09c"},
			wants: []string{"background: #09c"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &core.CSSBuckets{}
			compileCSS("n1", tt.props, b)
			css := b.String()
			for _, want := range tt.wants {
				if !strings.Contains(css, want) {
					t.Errorf("CSS 缺少 %q\n%s", want, css)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(css, n) {
					t.Errorf("CSS 不应包含 %q\n%s", n, css)
				}
			}
		})
	}
}
