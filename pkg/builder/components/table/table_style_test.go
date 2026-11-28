package table

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func styleCSS(t *testing.T, p *Props) string {
	t.Helper()
	_, out := tableCSSFor(p)
	return out
}

func mustContain(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("CSS 缺少 %q:\n%s", w, out)
		}
	}
}

func mustNotContain(t *testing.T, out string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(out, n) {
			t.Errorf("CSS 不应包含 %q:\n%s", n, out)
		}
	}
}

func TestTableCSSHeaderStyle(t *testing.T) {
	out := styleCSS(t, &Props{
		ThBg: "#111827", ThColor: "#f9fafb", ThFontSize: "15px",
		ThFontWeight: "700", ThAlign: "center", ThPad: "14px 18px",
	})
	mustContain(t, out,
		"background: #111827;",
		"color: #f9fafb;",
		"font-size: 15px;",
		"font-weight: 700;",
		"text-align: center;",
		"padding: 14px 18px;",
	)
	// 自定义规则必须排在基础规则之后，否则主题底纹会把它压回去。
	if strings.Index(out, ".sky-c-t thead th {") == strings.LastIndex(out, ".sky-c-t thead th {") {
		t.Fatalf("表头自定义规则缺失（只剩基础规则）:\n%s", out)
	}
	if strings.Index(out, "background: var(--sky-c-surface-muted, #f3f4f6);") >
		strings.Index(out, "background: #111827;") {
		t.Errorf("自定义表头背景应排在主题默认背景之后:\n%s", out)
	}
}

func TestTableCSSHeaderBorder(t *testing.T) {
	// 写 0 的表头线：整条声明不产出（空值丢声明），不是留一条 none。
	zero := styleCSS(t, &Props{ThBorderWidth: "0"})
	mustNotContain(t, zero, "border-bottom:", "border-bottom: none")

	colorOnly := styleCSS(t, &Props{ThBorderColor: "#ef4444"})
	mustContain(t, colorOnly, "border-bottom: 2px solid #ef4444;")

	full := styleCSS(t, &Props{ThBorderWidth: "3px", ThBorderColor: "#0ea5e9"})
	mustContain(t, full, "border-bottom: 3px solid #0ea5e9;")
}

func TestTableCSSCellStyle(t *testing.T) {
	out := styleCSS(t, &Props{
		TdColor: "#374151", TdFontSize: "13px", TdAlign: "right",
		TdPad: "8px 10px", TdBg: "#ffffff", RowHeight: "44px",
	})
	mustContain(t, out,
		".sky-c-t tbody td {",
		"color: #374151;",
		"font-size: 13px;",
		"text-align: right;",
		"padding: 8px 10px;",
		"background: #ffffff;",
		"height: 44px;",
	)
}

func TestTableCSSCaptionStyle(t *testing.T) {
	out := styleCSS(t, &Props{CaptionFontSize: "18px", CaptionColor: "#0f172a", CaptionAlign: "center"})
	mustContain(t, out, "font-size: 18px;", "color: #0f172a;", "text-align: center;")

	plain := styleCSS(t, &Props{})
	if strings.Count(plain, ".sky-c-t caption {") != 1 {
		t.Errorf("未设置标题样式时不该多出 caption 规则:\n%s", plain)
	}
}

func TestTableCSSBorderModeAll(t *testing.T) {
	out := styleCSS(t, &Props{
		BorderMode: borderModeAll, BorderWidth: "2px",
		BorderColor: "#94a3b8", BorderStyle: "dashed",
	})
	mustContain(t, out, "border: 2px dashed #94a3b8;")
}

func TestTableCSSBorderModeHorizontal(t *testing.T) {
	out := styleCSS(t, &Props{
		BorderMode: borderModeHorizontal, BorderWidth: "1px", BorderColor: "#cbd5e1",
	})
	mustContain(t, out, "border: 0;", "border-bottom: 1px solid #cbd5e1;")
	mustNotContain(t, out, "border-left:")
}

func TestTableCSSBorderModeVertical(t *testing.T) {
	out := styleCSS(t, &Props{BorderMode: borderModeVertical, BorderWidth: "1px"})
	mustContain(t, out,
		"border-left: 1px solid var(--sky-c-border-strong, #d1d5db);",
		".sky-c-t th:first-child, .sky-c-t td:first-child {",
	)
}

// TestTableCSSBorderTrulyOff 钉住用户上一轮的核心投诉：设 0 / 选「无」之后必须真的一条线都没有。
func TestTableCSSBorderTrulyOff(t *testing.T) {
	cases := []struct {
		name  string
		props *Props
	}{
		{"范围选无", &Props{Bordered: true, BorderMode: borderModeNone}},
		{"线宽 0", &Props{Bordered: true, BorderWidth: "0"}},
		{"线宽 0px", &Props{Bordered: true, BorderWidth: "0px"}},
		{"只填 0 没开 bordered", &Props{BorderWidth: "0"}},
		{"范围选无 + 颜色/宽度", &Props{BorderMode: borderModeNone, BorderColor: "#000000", BorderWidth: "2px"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := styleCSS(t, tc.props)
			// 表头分隔线也是线：这条路径上连声明都不该产出（不是留一条 none）。
			mustNotContain(t, out, "border: ", "border-left:", "border-bottom:", "border-top:", "border-right:")
		})
	}
}

func TestTableCSSStripeHoverColor(t *testing.T) {
	out := styleCSS(t, &Props{
		Striped: true, RowHover: true,
		StripeColor: "#f1f5f9", HoverColor: "#e2e8f0",
	})
	mustContain(t, out, "background: #f1f5f9;", "background: #e2e8f0;", "@media (hover: hover) {")
	mustNotContain(t, out, "rgba(0,0,0,0.04)", "rgba(0,0,0,0.05)")
}

// TestTableCSSLegacyByteCompat 单独守住布局声明，按历史快照核对未改动的视觉规则。
func TestTableCSSLegacyByteCompat(t *testing.T) {
	want, err := os.ReadFile("testdata/legacy_css.txt")
	if err != nil {
		t.Fatalf("读取兼容基线失败: %v", err)
	}
	combos := []struct {
		name  string
		props *Props
	}{
		{"empty", &Props{}},
		{"striped", &Props{Striped: true}},
		{"bordered", &Props{Bordered: true}},
		{"all-on", &Props{Striped: true, RowHover: true, Bordered: true}},
	}
	var got strings.Builder
	for _, c := range combos {
		_, out := tableCSSFor(c.props)
		// 新增滚动外壳单独守完整声明，其余历史视觉规则继续逐字节比较。
		layout := ".sky-c-t {\n  width: 100%;\n  min-width: 0;\n  max-width: 100%;\n  overflow-x: auto;\n}\n\n.sky-c-t:focus-visible {\n  outline: 2px solid var(--sky-c-primary, #2563eb);\n  outline-offset: 2px;\n}\n\n.sky-c-t > table {\n  width: max-content;\n  min-width: 100%;\n  border-collapse: collapse;\n}"
		if !strings.HasPrefix(out, layout) {
			t.Fatalf("滚动布局声明不符: %s", out)
		}
		out = strings.Replace(out, layout, ".sky-c-t {\n  width: 100%;\n  border-collapse: collapse;\n}", 1)
		readable := "  max-width: 32ch;\n  overflow-wrap: break-word;\n  word-break: keep-all;\n"
		if !strings.Contains(out, ".sky-c-t th, .sky-c-t td {\n"+readable) {
			t.Fatalf("列内容可读性声明不符: %s", out)
		}
		out = strings.Replace(out, readable, "", 1)
		fmt.Fprintf(&got, "===== %s =====\n%s\n", c.name, out)
	}
	base, cur := string(want), got.String()

	// 开过边框的旧文档：字节级零变化。
	for _, name := range []string{"bordered", "all-on"} {
		if b, c := cssSection(t, base, name), cssSection(t, cur, name); b != c {
			t.Errorf("旧文档（%s，bordered=true）产物变了:\n--- 基线 ---\n%s\n--- 当前 ---\n%s", name, b, c)
		}
	}

	// 未开边框的旧文档：唯一允许的差异是那条被修掉的表头默认分隔线 ——
	// 用户点名的「取消勾选显示边框之后表头下面还压着一条线」，除它之外逐字不变。
	removedLine := "  border-bottom: 2px solid var(--sky-c-border-strong, #d1d5db);\n"
	for _, name := range []string{"empty", "striped"} {
		wantNoLine := strings.ReplaceAll(cssSection(t, base, name), removedLine, "")
		if c := cssSection(t, cur, name); c != wantNoLine {
			t.Errorf("旧文档（%s，bordered=false）差异不止被修掉的那条表头线:\n--- 期望 ---\n%s\n--- 当前 ---\n%s", name, wantNoLine, c)
		}
		if strings.Contains(cssSection(t, cur, name), "border-bottom:") {
			t.Errorf("旧文档（%s）仍产出表头线:\n%s", name, cssSection(t, cur, name))
		}
	}
}

// cssSection 取出 "===== name =====" 段落的正文，用于逐段比较。
func cssSection(t *testing.T, dump, name string) string {
	t.Helper()
	head := "===== " + name + " =====\n"
	i := strings.Index(dump, head)
	if i < 0 {
		t.Fatalf("基线缺少 %s 段", name)
	}
	body := dump[i+len(head):]
	if j := strings.Index(body, "===== "); j >= 0 {
		body = body[:j]
	}
	return body
}

func TestIsZeroLength(t *testing.T) {
	zero := []string{"0", "0px", "0.0px", " 0 ", "0rem", "0%"}
	nonZero := []string{"", "1px", "0.5px", "var(--sky-border-width, 1px)", "calc(1px - 1px)", "thin"}
	for _, v := range zero {
		if !isZeroLength(v) {
			t.Errorf("%q 应判定为 0", v)
		}
	}
	for _, v := range nonZero {
		if isZeroLength(v) {
			t.Errorf("%q 不应判定为 0", v)
		}
	}
}
