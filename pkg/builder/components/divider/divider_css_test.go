package divider

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestDividerCSSNoInset(t *testing.T) {
	var b core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Style: "solid", Weight: "2px", Color: "#ccc"}, &b)
	out := b.String()
	for _, want := range []string{".sky-c-t {", "border-top: 2px solid #ccc", "margin: 0"} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
	for _, nw := range []string{".dt-line", ".dt-inset", "display: flex"} {
		if strings.Contains(out, nw) {
			t.Errorf("无嵌入时不该产出 %q\n%s", nw, out)
		}
	}
}

func TestDividerCSSWithInset(t *testing.T) {
	cases := []struct {
		name                string
		position            string
		leftFlex, rightFlex string
	}{
		{"靠左（左短右长）", PosLeft, "0.5", "1.5"},
		{"靠右（左长右短）", PosRight, "1.5", "0.5"},
		{"居中（等分）", PosCenter, "1", "1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var b core.CSSBuckets
			testCompileGeometryCSS("t", &Props{Inset: Inset{Kind: InsetText, Text: "或者", Position: c.position, Spacing: "8px", FontSize: "14px"}}, &b)
			out := b.String()
			for _, want := range []string{
				"display: flex",
				"width: 100%",
				".sky-c-t .dt-line {",
				".sky-c-t .dt-line:last-child {",
				"flex: " + c.leftFlex + ";",
				"flex: " + c.rightFlex + ";",
				".sky-c-t .dt-inset {",
				"padding: 0 8px",
				"white-space: normal",
				"overflow-wrap: anywhere",
				"min-width: 0",
				"font-size: 14px",
				".sky-c-t .dt-inset svg {",
				"width: 1em",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("产物缺少 %q\n%s", want, out)
				}
			}

			if strings.Contains(out, "margin: 0") {
				t.Errorf("有嵌入时不该产出纯线的 margin: 0\n%s", out)
			}
		})
	}
}

func TestDividerCSSWidthAndAlign(t *testing.T) {
	var b core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Align: "left", Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "60%", Mobile: "100%"}}}, &b)
	out := b.String()
	for _, want := range []string{"width: 60%", "margin-right: auto !important", "width: 100%", ".sky-c-t.sky-c-t {"} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "margin-left: 0") {
		t.Errorf("左对齐不该再写 margin-left:0（会吃掉作者外边距）:\n%s", out)
	}

	if n := strings.Count(out, "width: 6"); n != 1 {
		t.Errorf("桌面宽度应只出现一次，实际 %d 次:\n%s", n, out)
	}

	// 宽度为空且非居中：兜底半宽，让对齐有可见效果。
	var b2 core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Align: "right"}, &b2)
	out2 := b2.String()
	for _, want := range []string{"width: 50%", "margin-left: auto"} {
		if !strings.Contains(out2, want) {
			t.Errorf("空宽度右对齐缺少 %q:\n%s", want, out2)
		}
	}

	// 宽度为 auto（页脚分隔线靠外边距内缩）：对齐不产出，作者外边距保留。
	var b3 core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Align: "center", Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "auto"}}}, &b3)
	out3 := b3.String()
	if strings.Contains(out3, "margin-left: auto") || strings.Contains(out3, "margin-right: auto") {
		t.Errorf("auto 宽度不该产出对齐外边距:\n%s", out3)
	}
}
