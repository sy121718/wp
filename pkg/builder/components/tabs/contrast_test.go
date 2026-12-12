package tabs

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// 独立核对编译结果，不以生产代码的亮度阈值作为测试预期。
func TestSegmentedContrast(t *testing.T) {
	linear := func(v int) float64 {
		s := float64(v) / 255
		if s <= .04045 {
			return s / 12.92
		}
		return math.Pow((s+.055)/1.055, 2.4)
	}
	luminance := func(rgb int) float64 {
		return .2126*linear(rgb>>16) + .7152*linear(rgb>>8&255) + .0722*linear(rgb&255)
	}
	check := func(hex string, rgb int) {
		t.Helper()
		css := tabsCSSFor(&Props{NavStyle: "segmented", ActiveColor: hex, Tabs: []Tab{{Label: "一"}}})
		_, rule, found := strings.Cut(css, "background: "+hex+";\n  color: ")
		if !found {
			t.Fatalf("%s 缺少选中态前景色", hex)
		}
		color, _, _ := strings.Cut(rule, ";")
		fg, ok := map[string]int{"#fff": 0xffffff, "#111827": 0x111827, "#000": 0, "var(--sky-c-on-primary, #fff)": 0xffffff}[color]
		if !ok {
			t.Fatalf("%s 未识别的前景色 %s", hex, color)
		}
		a, b := luminance(rgb), luminance(fg)
		if ratio := (max(a, b) + .05) / (min(a, b) + .05); ratio < 4.5 {
			t.Fatalf("选中态 %s 上的 %s 对比度 %.3f:1，普通文字至少 4.5:1", hex, color, ratio)
		}
	}
	for n := range 256 {
		check(fmt.Sprintf("#%06x", n*0x010101), n*0x010101)
	}
	check("#f00", 0xff0000)
	check("#FC5F2B", 0xfc5f2b)
	check("#00aa00", 0x00aa00)
}

func TestTabsFilledForeground(t *testing.T) {
	for _, style := range []string{"", "pills", "segmented", "stage", "underline"} {
		css := tabsCSSFor(&Props{NavStyle: style, ActiveColor: "#999", Tabs: []Tab{{Label: "一"}}})
		want := style != "stage" && style != "underline"
		if strings.Contains(css, "background: #999;\n  color: #111827;") != want {
			t.Errorf("样式 %q 实色配对判定错误，应为 %t", style, want)
		}
	}
}
