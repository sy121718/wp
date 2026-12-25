package matrixdigits

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestMatrixDigitsSplitFlap(t *testing.T) {
	p := &Props{Readings: "12:34\n56:78", DisplayMode: "splitflap"}
	if err := validateExtra(p, "m1"); err != nil {
		t.Fatalf("合法 splitflap 校验失败: %v", err)
	}
	b := &core.CSSBuckets{}
	CompileCSS("m1", p, b)
	css := b.String()
	for _, want := range []string{".sky-md-flaps", ".sky-md-flap", "@keyframes sky-md-flap-drop"} {
		if !strings.Contains(css, want) {
			t.Errorf("splitflap CSS 缺少 %q", want)
		}
	}
	if strings.Contains(css, ".sky-md-dot.is-on") {
		t.Errorf("splitflap 模式不应产出 LED 点阵样式")
	}
	v := BuildView(p)
	if !v.SplitFlap || len(v.FlapChars) != 5 {
		t.Errorf("BuildView 应拆分 5 个翻牌字符，实际 SplitFlap=%v len=%d", v.SplitFlap, len(v.FlapChars))
	}
}
