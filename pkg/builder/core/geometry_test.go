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
	for _, want := range []string{"position: absolute", "left: 10%", "right: 10%", "position: static", "top: auto", "bottom: auto", "width: 320px", "width: 50%", "height: auto", "height: 80px"} {
		if !strings.Contains(css, want) {
			t.Errorf("缺少 %s: %s", want, css)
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
