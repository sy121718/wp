package table

import (
	"reflect"
	"strings"
	"testing"
)

// borderDecls 摘出产物里所有与线有关的声明（border-collapse 是排版行为，不是线，排除）。
//
// 用精确声明列表而不是 strings.Contains(css, "border") 做判据：
// 后者对 "border-collapse"、"border-radius"、"border-spacing" 都会误判。
func borderDecls(css string) []string {
	var out []string
	for _, line := range strings.Split(css, "\n") {
		d := strings.TrimSpace(line)
		if !strings.HasPrefix(d, "border") || strings.HasPrefix(d, "border-collapse") {
			continue
		}
		out = append(out, d)
	}
	return out
}

// TestTableCSSNoBorderEmitsNoBorderDeclaration 钉住用户报的缺陷：
// 取消勾选「显示边框」之后，产物里一条线都不该留下（连表头那条 2px 默认线也没有）。
//
// 修复前的根因是 compileCSS 用原始字段 p.BorderMode 判「无线」，
// 而没设内线范围时该字段是空串、计算后的 mode 才回落到 none。
func TestTableCSSNoBorderEmitsNoBorderDeclaration(t *testing.T) {
	cases := []struct {
		name  string
		props *Props
	}{
		{"默认（bordered=false，未设内线范围）", &Props{}},
		{"范围选无", &Props{Bordered: true, BorderMode: borderModeNone}},
		{"线宽 0", &Props{Bordered: true, BorderWidth: "0"}},
		{"线宽 0px", &Props{Bordered: true, BorderWidth: "0px"}},
		{"只填 0 没开 bordered", &Props{BorderWidth: "0"}},
		{"范围选无 + 颜色/宽度/线型", &Props{BorderMode: borderModeNone, BorderColor: "#000000", BorderWidth: "2px", BorderStyle: "dashed"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := borderDecls(styleCSS(t, tc.props))
			if len(got) != 0 {
				t.Fatalf("关闭边框后仍有线声明: %v", got)
			}
		})
	}
}

// TestTableCSSBorderedKeepsLegacyLines 钉住旧文档（bordered=true）的形状不变。
func TestTableCSSBorderedKeepsLegacyLines(t *testing.T) {
	got := borderDecls(styleCSS(t, &Props{Bordered: true}))
	want := []string{
		"border-bottom: 2px solid var(--sky-c-border-strong, #d1d5db);",
		"border: var(--sky-border-width, 1px) solid var(--sky-c-border-strong, #d1d5db);",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("bordered=true 产物变了:\n got=%v\nwant=%v", got, want)
	}
}

// TestTableCSSHorizontalOnly 钉住「仅横线」：只出横线，且表头下框线跟随作者给的
// 宽度/颜色，不再被基础规则里那条 2px 默认线压回去。
func TestTableCSSHorizontalOnly(t *testing.T) {
	got := borderDecls(styleCSS(t, &Props{
		BorderMode: borderModeHorizontal, BorderWidth: "1px", BorderColor: "#cbd5e1",
	}))
	want := []string{"border: 0;", "border-bottom: 1px solid #cbd5e1;"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("仅横线产物不对:\n got=%v\nwant=%v", got, want)
	}
}

// TestTableCSSVerticalOnly 钉住「仅竖线」：不能顺带漏出横线。
func TestTableCSSVerticalOnly(t *testing.T) {
	got := borderDecls(styleCSS(t, &Props{BorderMode: borderModeVertical, BorderWidth: "1px"}))
	want := []string{
		"border: 0;",
		"border-left: 1px solid var(--sky-c-border-strong, #d1d5db);",
		"border-left: 0;",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("仅竖线产物不对:\n got=%v\nwant=%v", got, want)
	}
}

// TestTableCSSHeaderLineExplicitWins 钉住优先级：作者显式给的表头线，任何模式下都尊重
// （比「内线范围」更具体的意图）。
func TestTableCSSHeaderLineExplicitWins(t *testing.T) {
	got := borderDecls(styleCSS(t, &Props{BorderMode: borderModeNone, ThBorderColor: "#ef4444"}))
	want := []string{"border-bottom: 2px solid #ef4444;"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("显式表头线在「范围选无」下应保留:\n got=%v\nwant=%v", got, want)
	}

	zero := borderDecls(styleCSS(t, &Props{Bordered: true, ThBorderWidth: "0"}))
	wantZero := []string{"border: var(--sky-border-width, 1px) solid var(--sky-c-border-strong, #d1d5db);"}
	if !reflect.DeepEqual(zero, wantZero) {
		t.Fatalf("表头线写 0 时只该剩内线:\n got=%v\nwant=%v", zero, wantZero)
	}
}
