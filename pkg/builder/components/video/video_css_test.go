package video

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// ruleBody 取 CSS 里第一条指定选择器规则的声明块，用来断言某条规则内部形状。
func ruleBody(css, header string) string {
	i := strings.Index(css, header)
	if i < 0 {
		return ""
	}
	rest := css[i+len(header):]
	if j := strings.Index(rest, "}"); j >= 0 {
		return rest[:j]
	}
	return rest
}

func TestVideoCSSRatio(t *testing.T) {
	cases := []struct {
		name  string
		ratio string
		pad   string
	}{
		{"缺省 16:9", "", "16 / 9"},
		{"4:3", "4:3", "4 / 3"},
		{"1:1", "1:1", "1 / 1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var b core.CSSBuckets
			p := &Props{Advanced: core.AdvancedProps{AspectRatio: core.ResponsiveString{Desktop: c.pad}}}
			compileCSS("t", p, &b)
			core.CompileAdvanced("t", &p.Advanced, &b)
			out := b.String()
			if !strings.Contains(out, "aspect-ratio: "+c.pad) {
				t.Errorf("产物缺少 aspect-ratio: %s\n%s", c.pad, out)
			}
		})
	}

	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	if strings.Contains(b.String(), "padding-top") {
		t.Errorf("auto 不该产出 padding-top:\n%s", b.String())
	}
}

func TestVideoCSSAlignAndOptional(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	out := b.String()
	for _, want := range []string{"width: 100%", "margin-left: auto", "margin-right: auto", "max-width: 100%", "border-radius: inherit"} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	var l core.CSSBuckets
	compileCSS("t", &Props{Align: "left", Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "100%"}}}, &l)
	out2 := l.String()
	for _, want := range []string{"margin-left: 0", "margin-right: auto"} {
		if !strings.Contains(out2, want) {
			t.Errorf("产物缺少 %q\n%s", want, out2)
		}
	}
}

// 根是 grid 容器、比例框是 grid 单元且自己建立包含块：
// 作者把公共定位切成 static 后，播放器仍相对比例框铺满。
func TestVideoFrameContainmentIndependentOfPosition(t *testing.T) {
	p := &Props{Advanced: core.AdvancedProps{Position: core.ResponsiveString{Desktop: "static"}}}
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	core.CompileAdvanced("t", &p.Advanced, &b)
	out := b.String()

	root := ruleBody(out, ".sky-c-t {")
	if !strings.Contains(root, "display: grid") {
		t.Fatalf("根应为 grid 容器:\n%s", out)
	}
	if strings.Contains(root, "position: relative") {
		t.Fatalf("根的定位不应再参与包含块:\n%s", out)
	}

	frame := ruleBody(out, ".sky-c-t .sky-video-frame {")
	if !strings.Contains(frame, "position: relative") {
		t.Fatalf("比例框必须自己建立包含块:\n%s", out)
	}
	if strings.Contains(frame, "position: absolute") || strings.Contains(frame, "inset: 0") {
		t.Fatalf("比例框不应再绝对定位到根上:\n%s", out)
	}
	if !strings.Contains(frame, "grid-area: 1 / 1") {
		t.Fatalf("比例框应占据唯一 grid 单元:\n%s", out)
	}

	player := ruleBody(out, ".sky-c-t .sky-video-frame iframe, .sky-c-t .sky-video-frame video {")
	if !strings.Contains(player, "position: absolute") {
		t.Fatalf("播放器仍应绝对定位铺满比例框:\n%s", out)
	}
	if !strings.Contains(out, "position: static") {
		t.Fatalf("作者切到 static 的公共声明应仍然落地（高级面板在组件样式之后）:\n%s", out)
	}
}

// 圆角只有高级面板一个入口：单角 8px 时另外三角补 0，私有圆角字段已删除。
func TestVideoRadiusComesOnlyFromAdvanced(t *testing.T) {
	p := &Props{Advanced: core.AdvancedProps{Radius: core.ResponsiveRadius{Desktop: core.RadiusProps{TopLeft: "8px"}}}}
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	core.CompileAdvanced("t", &p.Advanced, &b)
	out := b.String()

	if !strings.Contains(out, "border-radius: 8px 0 0 0") {
		t.Fatalf("单角圆角应补足四值:\n%s", out)
	}
	base := ruleBody(out, ".sky-c-t {")
	if strings.Contains(base, "border-radius") {
		t.Fatalf("组件基样式不应再产出圆角（避免与高级面板双入口）:\n%s", out)
	}
}
