package core

import (
	"strings"
	"testing"
)

func TestGeometryResponsiveCascade(t *testing.T) {
	a := &AdvancedProps{Position: ResponsiveString{Desktop: "absolute", Mobile: "static"}, OffsetX: ResponsiveString{Desktop: "10%"}, OffsetXDir: ResponsiveString{Tablet: "right"}, Width: ResponsiveString{Desktop: "320px", Tablet: "50%"}, Height: ResponsiveString{Desktop: "auto", Mobile: "80px"}}
	b := &CSSBuckets{}
	CompileAdvanced("g", a, b)
	css := b.String()
	for _, want := range []string{"position: absolute", "left: 10%", "right: 10%", "position: static", "top: auto", "bottom: auto", "width: min(100%, 320px)", "width: 50%", "height: auto", "height: 80px"} {
		if !strings.Contains(css, want) {
			t.Errorf("缺少 %s: %s", want, css)
		}
	}
}

func TestGeometryWidthCap(t *testing.T) {
	cases := []struct {
		prop  string
		value string
		want  string
	}{
		{"width", "1260px", "min(100%, 1260px)"},
		{"min-width", "320px", "min(100%, 320px)"},
		{"width", "12.5px", "min(100%, 12.5px)"},
		{"min-width", ".5px", "min(100%, .5px)"},
		{"width", " 480PX ", "min(100%, 480px)"},
		{"width", "0px", "0px"},
		{"min-width", "0px", "0px"},
		{"min-width", "0.0px", "0.0px"},
		{"width", "0", "0"},
		{"width", "-10px", "-10px"},
		{"width", "50%", "50%"},
		{"min-width", "100%", "100%"},
		{"width", "80vw", "80vw"},
		{"width", "24rem", "24rem"},
		{"width", "auto", "auto"},
		{"min-width", "min-content", "min-content"},
		{"width", "fit-content", "fit-content"},
		{"width", "min(100%, 320px)", "min(100%, 320px)"},
		{"max-width", "1200px", "1200px"},
		{"height", "80px", "80px"},
		{"min-height", "40px", "40px"},
		{"max-height", "600px", "600px"},
	}
	for _, tc := range cases {
		if got := widthCap(tc.prop, tc.value); got != tc.want {
			t.Errorf("widthCap(%q, %q) = %q，期望 %q", tc.prop, tc.value, got, tc.want)
		}
	}

	b := &CSSBuckets{}
	CompileAdvanced("cap", &AdvancedProps{
		Width:     ResponsiveString{Desktop: "1260px", Tablet: "80vw", Mobile: "auto"},
		MinWidth:  ResponsiveString{Desktop: "420.5px", Tablet: "0px"},
		MaxWidth:  ResponsiveString{Desktop: "1440px"},
		Height:    ResponsiveString{Desktop: "200px"},
		MinHeight: ResponsiveString{Desktop: "60px"},
	}, b)
	css := b.String()
	for _, want := range []string{
		"width: min(100%, 1260px);",
		"min-width: min(100%, 420.5px);",
		"max-width: 1440px;",
		"height: 200px;",
		"min-height: 60px;",
		"width: 80vw;",
		"min-width: 0px;",
		"width: auto;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("编译产物缺少 %q:\n%s", want, css)
		}
	}
}

func TestGeometryValidation(t *testing.T) {
	for _, a := range []*AdvancedProps{{OffsetX: ResponsiveString{Desktop: "none"}}, {Width: ResponsiveString{Desktop: "none"}}, {MaxWidth: ResponsiveString{Desktop: "auto"}}, {Width: ResponsiveString{Mobile: "-1px"}}, {Position: ResponsiveString{Tablet: "float"}}, {Height: ResponsiveString{Desktop: "calc(10px)"}}, {AspectRatio: ResponsiveString{Mobile: "1; color:red"}}, {OffsetX: ResponsiveString{Desktop: "10px; color:red"}}} {
		if err := ValidateAdvanced(a, "g", nil); err == nil {
			t.Errorf("非法几何值被接受: %+v", a)
		}
	}
	for _, a := range []*AdvancedProps{{}, {Width: ResponsiveString{Desktop: "auto", Tablet: "50%"}}, {OffsetY: ResponsiveString{Mobile: "-2.5rem"}}, {AspectRatio: ResponsiveString{Desktop: "16 / 9", Mobile: "auto"}}, {Position: ResponsiveString{Mobile: "static"}}} {
		if err := ValidateAdvanced(a, "g", nil); err != nil {
			t.Errorf("合法几何值: %v", err)
		}
	}
	b := &CSSBuckets{}
	CompileAdvanced("g", &AdvancedProps{}, b)
	if b.String() != "" {
		t.Fatalf("空属性产生 CSS: %s", b.String())
	}
}
func TestGeometryPositionOverridesStickyBase(t *testing.T) {
	for _, position := range []ResponsiveString{{Desktop: "absolute"}, {Mobile: "absolute"}, {}} {
		a := &AdvancedProps{Position: position, Interaction: InteractionProps{Sticky: true, StickyTop: "12px"}}
		b := &CSSBuckets{}
		CompileAdvanced("g", a, b)
		css := b.String()
		sticky := strings.Index(css, "position: sticky")
		if sticky < 0 {
			t.Fatal(css)
		}
		if position.Desktop != "" && strings.LastIndex(css, "position: absolute") < sticky {
			t.Fatal("公共桌面定位未覆盖sticky", css)
		}
		if position.Mobile != "" && !strings.Contains(css, "@media (max-width: 767px)") {
			t.Fatal("手机定位未分端", css)
		}
		if position.Desktop == "" && position.Mobile == "" && strings.Contains(css, "position: absolute") {
			t.Fatal("清空覆盖未恢复sticky", css)
		}
	}
}

func TestGeometryAlignmentAndFullWidth(t *testing.T) {
	cases := []struct {
		name string
		adv  *AdvancedProps
		want []string
	}{
		{
			name: "适应全宽",
			adv:  &AdvancedProps{Width: ResponsiveString{Desktop: "100%"}},
			want: []string{"width: 100%;"},
		},
		{
			name: "水平居中",
			adv:  &AdvancedProps{Margin: ResponsiveSpacing{Desktop: Spacing{Left: "auto", Right: "auto"}}},
			want: []string{"margin-left: auto;", "margin-right: auto;"},
		},
		{
			name: "靠左对齐",
			adv:  &AdvancedProps{Margin: ResponsiveSpacing{Desktop: Spacing{Left: "0px", Right: "auto"}}},
			want: []string{"margin-left: 0px;", "margin-right: auto;"},
		},
		{
			name: "靠右对齐",
			adv:  &AdvancedProps{Margin: ResponsiveSpacing{Desktop: Spacing{Left: "auto", Right: "0px"}}},
			want: []string{"margin-left: auto;", "margin-right: 0px;"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateAdvanced(tc.adv, "g", nil); err != nil {
				t.Fatalf("校验失败: %v", err)
			}
			b := &CSSBuckets{}
			CompileAdvanced("g", tc.adv, b)
			css := b.String()
			for _, w := range tc.want {
				if !strings.Contains(css, w) {
					t.Errorf("缺少 %q\n%s", w, css)
				}
			}
		})
	}
}
