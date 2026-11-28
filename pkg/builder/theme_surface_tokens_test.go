package builder

import (
	"strings"
	"testing"
)

func themeVarLines(colors ThemeColors) string {
	return strings.Join(themeVars(&ThemeSettings{Colors: colors}), "\n")
}

// 次级表面令牌由表面色掺入文字色派生：组件（表头底、条纹、进度轨道）取的就是这两个名字。
func TestThemeVarsDerivesSurfaceShades(t *testing.T) {
	vars := themeVarLines(ThemeColors{Surface: "#ffffff", Text: "#111111"})
	for _, want := range []string{
		"--sky-c-surface: #ffffff",
		"--sky-c-surface-muted: #f5f5f5",
		"--sky-c-surface-alt: #f0f0f0",
	} {
		if !strings.Contains(vars, want) {
			t.Fatalf("缺少 %q\n%s", want, vars)
		}
	}
}

// 非 hex 或任一端缺失时不产出令牌：组件自带的 var(--x, 兜底) 才是安全出口。
func TestThemeVarsSkipsSurfaceShadesWithoutHex(t *testing.T) {
	cases := map[string]ThemeColors{
		"表面是 rgb()": {Surface: "rgb(255, 255, 255)", Text: "#111111"},
		"缺文字色":      {Surface: "#ffffff"},
		"缺表面色":      {Text: "#111111"},
		"表面值非法":     {Surface: "#12", Text: "#111111"},
	}
	for name, colors := range cases {
		t.Run(name, func(t *testing.T) {
			vars := themeVarLines(colors)
			if strings.Contains(vars, "c-surface-muted") || strings.Contains(vars, "c-surface-alt") {
				t.Fatalf("不该派生次级表面令牌\n%s", vars)
			}
		})
	}
}

// 短写 hex 先展开再混合；整数截断是确定行为（255*96/100 = 244）。
func TestSurfaceShadeNormalizesShorthandHex(t *testing.T) {
	got, ok := surfaceShade("#fff", "#000", 96)
	if !ok || got != "#f4f4f4" {
		t.Fatalf("surfaceShade(#fff, #000, 96) = %q, %v；期望 #f4f4f4, true", got, ok)
	}
	if _, ok := surfaceShade("#fff", "black", 96); ok {
		t.Fatal("非 hex 输入应返回 false")
	}
}
