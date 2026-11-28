package spacer

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestSpacerCSSRules(t *testing.T) {
	var b core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Advanced: core.AdvancedProps{Height: core.ResponsiveString{Desktop: "80px", Tablet: "40px", Mobile: "20px"}}}, &b)
	out := b.String()
	for _, want := range []string{"height: 80px", "height: 40px", "height: 20px"} {
		if !strings.Contains(out, want) {
			t.Errorf("三端高度缺少 %q\n%s", want, out)
		}
	}

	var b2 core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Advanced: core.AdvancedProps{Height: core.ResponsiveString{Desktop: "10px"}}}, &b2)
	out2 := b2.String()
	if !strings.Contains(out2, "height: 10px") {
		t.Errorf("桌面端高度缺失:\n%s", out2)
	}
	if n := strings.Count(out2, "height:"); n != 1 {
		t.Errorf("未设置的断点不应产出声明，实际 %d 条 height:\n%s", n, out2)
	}

	var b3 core.CSSBuckets
	testCompileGeometryCSS("t", &Props{}, &b3)
	out3 := b3.String()
	for _, line := range strings.Split(out3, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "height:") {
			t.Errorf("全空高度不应产出 height 声明:\n%s", out3)
		}
	}
	for _, want := range []string{"[data-sky-id]", "min-height: 28px"} {
		if !strings.Contains(out3, want) {
			t.Errorf("全空高度缺少画布命中区 %q:\n%s", want, out3)
		}
	}

	var b4 core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Advanced: core.AdvancedProps{Height: core.ResponsiveString{Tablet: "24px"}}}, &b4)
	out4 := b4.String()
	if !strings.Contains(out4, "min-height: 28px") {
		t.Errorf("桌面端为空时缺少画布命中区:\n%s", out4)
	}
	for _, want := range []string{"@media (max-width: 1024px)", "@media (max-width: 767px)"} {
		if !strings.Contains(out4, want) {
			t.Errorf("有高度的断点未复位 min-height %q:\n%s", want, out4)
		}
	}

	// :where() 让画布命中区与几何规则同特异性，几何里的 min-height 后写覆盖。
	var b5 core.CSSBuckets
	testCompileGeometryCSS("t", &Props{Advanced: core.AdvancedProps{MinHeight: core.ResponsiveString{Desktop: "40px"}}}, &b5)
	out5 := b5.String()
	hit := strings.Index(out5, ":where([data-sky-id])")
	geo := strings.Index(out5, "min-height: 40px")
	if hit < 0 || geo < 0 || hit > geo {
		t.Errorf("画布命中区应先用 :where 输出、作者 min-height 后写覆盖，hit=%d geo=%d:\n%s", hit, geo, out5)
	}
}
