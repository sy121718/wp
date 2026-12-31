package spacer

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestSpacerCSSRules(t *testing.T) {
	var b core.CSSBuckets
	testCompileGeometryCSS(t, &Props{Advanced: core.AdvancedProps{Height: core.ResponsiveString{Desktop: "80px", Tablet: "40px", Mobile: "20px"}}}, &b)
	out := b.String()
	for _, want := range []string{"height: 80px", "height: 40px", "height: 20px"} {
		if !strings.Contains(out, want) {
			t.Errorf("三端高度缺少 %q\n%s", want, out)
		}
	}

	var b2 core.CSSBuckets
	testCompileGeometryCSS(t, &Props{Advanced: core.AdvancedProps{Height: core.ResponsiveString{Desktop: "10px"}}}, &b2)
	out2 := b2.String()
	if !strings.Contains(out2, "height: 10px") {
		t.Errorf("桌面端高度缺失:\n%s", out2)
	}
	if n := strings.Count(out2, "height:"); n != 1 {
		t.Errorf("未设置的断点不应产出声明，实际 %d 条 height:\n%s", n, out2)
	}

	var b3 core.CSSBuckets
	testCompileGeometryCSS(t, &Props{}, &b3)
	out3 := b3.String()
	for _, line := range strings.Split(out3, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "height:") {
			t.Errorf("全空高度不应产出 height 声明:\n%s", out3)
		}
	}
	if strings.Contains(out3, "min-height:") || strings.Contains(out3, "data-sky-id") {
		t.Fatalf("发布样式不应夹带画布命中区: %s", out3)
	}

	var b4 core.CSSBuckets
	testCompileGeometryCSS(t, &Props{Advanced: core.AdvancedProps{Height: core.ResponsiveString{Tablet: "24px"}, MinHeight: core.ResponsiveString{Desktop: "40px"}}}, &b4)
	out4 := b4.String()
	if !strings.Contains(out4, "min-height: 40px") || !strings.Contains(out4, "height: 24px") || strings.Contains(out4, "data-sky-id") {
		t.Fatalf("间隔应只输出作者设置的尺寸: %s", out4)
	}
}
