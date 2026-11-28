package core

import (
	"strings"
	"testing"
)

// 圆角简写必须是四值：空角补 "0"。
// 否则只填一个角时得到 "8px   "，CSS 会把它解释成四角都是 8px —— 语义漂移。
func TestRadiusPropsCSSFillsEmptyCornersWithZero(t *testing.T) {
	cases := []struct {
		name string
		r    RadiusProps
		want string
	}{
		{"全空", RadiusProps{}, ""},
		{"单角", RadiusProps{TopLeft: "8px"}, "8px 0 0 0"},
		{"两角对角", RadiusProps{TopLeft: "8px", BottomRight: "8px"}, "8px 0 8px 0"},
		{"三角", RadiusProps{TopLeft: "8px", TopRight: "12px", BottomLeft: "4px"}, "8px 12px 0 4px"},
		{"四角", RadiusProps{TopLeft: "8px", TopRight: "12px", BottomRight: "16px", BottomLeft: "4px"}, "8px 12px 16px 4px"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.r.CSS()
			if got != tc.want {
				t.Fatalf("RadiusProps.CSS() = %q, want %q", got, tc.want)
			}
			if strings.Contains(got, "  ") {
				t.Fatalf("空角必须补 0，不能留下连续空格: %q", got)
			}
		})
	}
}

// 编译端必须把四值简写原样写进桌面桶，不能让单角值退化成「四角统一」。
func TestCompileAdvancedRadiusWritesFourValueShorthand(t *testing.T) {
	a := &AdvancedProps{Radius: ResponsiveRadius{Desktop: RadiusProps{TopLeft: "8px"}}}
	b := &CSSBuckets{}
	CompileAdvanced("radar", a, b)
	css := b.String()
	if !strings.Contains(css, "border-radius: 8px 0 0 0") {
		t.Fatalf("单角圆角应编译为四值简写，实际:\n%s", css)
	}
	if strings.Contains(css, "@media") {
		t.Fatalf("只有桌面圆角时不应产出端级媒体查询: %s", css)
	}
}

// 三端各落各的桶；空端不出声明，靠 CSS 级联继承上一端。
func TestResponsiveRadiusCompilesPerDeviceBuckets(t *testing.T) {
	a := &AdvancedProps{Radius: ResponsiveRadius{
		Desktop: RadiusProps{TopLeft: "8px"},
		Tablet:  RadiusProps{TopLeft: "4px", BottomRight: "4px"},
	}}
	b := &CSSBuckets{}
	CompileAdvanced("radar", a, b)
	css := b.String()

	desktop := cssBeforeFirstMedia(css)
	tablet := mediaSection(css, "@media (max-width: 1024px)")
	mobile := mediaSection(css, "@media (max-width: 767px)")
	if !strings.Contains(desktop, "border-radius: 8px 0 0 0") {
		t.Fatalf("桌面圆角缺失或不是四值简写:\n%s", css)
	}
	if !strings.Contains(tablet, "border-radius: 4px 0 4px 0") {
		t.Fatalf("平板圆角缺失:\n%s", css)
	}
	if strings.Contains(mobile, "border-radius") {
		t.Fatalf("手机端未配置圆角时不应产出声明（应继承平板）:\n%s", css)
	}
	if strings.Contains(tablet, "8px 0 0 0") && strings.Count(tablet, "border-radius") != 1 {
		t.Fatalf("平板桶只应有自己的圆角覆盖:\n%s", css)
	}
}

// 全空的三端圆角一条声明都不产出（存量文档不受影响）。
func TestResponsiveRadiusEmptyCompilesNothing(t *testing.T) {
	b := &CSSBuckets{}
	CompileAdvanced("radar", &AdvancedProps{}, b)
	if css := b.String(); strings.Contains(css, "border-radius") {
		t.Fatalf("空圆角不应产出声明:\n%s", css)
	}
}

func cssBeforeFirstMedia(css string) string {
	if i := strings.Index(css, "@media"); i >= 0 {
		return css[:i]
	}
	return css
}

func mediaSection(css, query string) string {
	i := strings.Index(css, query)
	if i < 0 {
		return ""
	}
	rest := css[i+len(query):]
	if j := strings.Index(rest, "@media"); j >= 0 {
		rest = rest[:j]
	}
	return rest
}
