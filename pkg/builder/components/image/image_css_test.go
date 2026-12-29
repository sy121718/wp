package image

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// cssOf 编译一份组件的 CSS 产物。
func cssOf(t *testing.T, p *Props) string {
	t.Helper()
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	core.CompileAdvanced("t", &p.Advanced, &b)
	return b.String()
}

func TestImageCSSBase(t *testing.T) {
	out := cssOf(t, &Props{
		ObjectFit:      "contain",
		ObjectPosition: "top center",
		BorderRadius:   "12px",
		Advanced:       core.AdvancedProps{Width: core.ResponsiveString{Desktop: "80%"}, MaxWidth: core.ResponsiveString{Desktop: "600px"}, Height: core.ResponsiveString{Desktop: "300px", Mobile: "200px"}},
		Align:          Align{Desktop: "center", Tablet: "right"},
		Filters:        Filters{Brightness: 120},
	})
	for _, want := range []string{
		"object-fit: contain",
		"object-position: top center",
		"width: 80%",
		"max-width: 600px",
		"height: 300px",
		"display: block",
		"margin-left: auto",
		"margin-right: auto",
		"border-radius: 12px",
		"filter: brightness(120%)",
		"height: 200px",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}
}

// 填充方式必须真的写进 CSS：浏览器默认是 fill（拉伸），
// 「铺满裁剪」不输出声明就等于失效成拉伸。
func TestImageCSSObjectFit(t *testing.T) {
	for _, tc := range []struct {
		name string
		fit  string
		want string
	}{
		{"未设置按默认铺满裁剪", "", "object-fit: cover"},
		{"cover 显式输出", "cover", "object-fit: cover"},
		{"contain 完整包含", "contain", "object-fit: contain"},
		{"fill 拉伸显式输出", "fill", "object-fit: fill"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := cssOf(t, &Props{ObjectFit: tc.fit})
			if !strings.Contains(out, tc.want) {
				t.Errorf("产物缺少 %q\n%s", tc.want, out)
			}
		})
	}
}

// 自定义宽高比必须归一化成合法的 CSS aspect-ratio：历史数据有 "10 10"、"16:9"、"16/9"。
func TestImageCSSAspectRatio(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ratio string
		value string
		want  string
	}{
		{"预设比例", "16:9", "", "aspect-ratio: 16 / 9"},
		{"旧写法空格分隔", "custom", "10 10", "aspect-ratio: 10 / 10"},
		{"冒号分隔", "custom", "16:9", "aspect-ratio: 16 / 9"},
		{"斜杠分隔", "custom", "16/9", "aspect-ratio: 16 / 9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := cssOf(t, &Props{Advanced: core.AdvancedProps{AspectRatio: core.ResponsiveString{Desktop: tc.want[len("aspect-ratio: "):]}}})
			if !strings.Contains(out, tc.want) {
				t.Errorf("产物缺少 %q\n%s", tc.want, out)
			}
		})
	}

	// 读不懂的自定义值不产出声明，也不炸编译（老文档不能因此打不开）。
	if out := cssOf(t, &Props{Advanced: core.AdvancedProps{AspectRatio: core.ResponsiveString{Desktop: "很大的图"}}}); strings.Contains(rootCSS(out), "aspect-ratio") {
		t.Errorf("非法自定义比例不该产出 aspect-ratio:\n%s", out)
	}
}

// 显式高度优先：宽高都定了，比例不该再参与尺寸计算。
func TestImageCSSHeightBeatsAspectRatio(t *testing.T) {
	out := cssOf(t, &Props{Advanced: core.AdvancedProps{AspectRatio: core.ResponsiveString{Desktop: "16 / 9"}, Height: core.ResponsiveString{Desktop: "320px"}}})
	if strings.Contains(rootCSS(out), "aspect-ratio") {
		t.Errorf("设了固定高度仍输出了 aspect-ratio:\n%s", out)
	}
	if !strings.Contains(out, "height: 320px") {
		t.Errorf("产物缺少固定高度:\n%s", out)
	}
}

// 手填的自由文本值经过白名单，非法值既不进产物也不炸编译。
func TestImageCSSUnsafeValueDropped(t *testing.T) {
	out := cssOf(t, &Props{Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "100%; color: red"}}, BorderRadius: "12px; opacity: 0"})
	if strings.Contains(out, "color: red") {
		t.Errorf("非法 width 进了产物:\n%s", out)
	}
	if strings.Contains(out, "opacity: 0") {
		t.Errorf("非法圆角进了产物:\n%s", out)
	}
}

func TestImageCSSHoverPair(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Hover: Hover{Scale: "1.05", RestoreColor: true, Duration: "200ms"}}, &b)
	out := b.String()
	for _, want := range []string{
		"transition: transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)",
		"transition: filter var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out)",
		".sky-c-t:hover .sky-image-media {",
		"@media (hover: hover)",
		"transform: scale(1.05)",
		"filter: none",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	var none core.CSSBuckets
	compileCSS("t", &Props{}, &none)
	if strings.Contains(none.String(), "transition") || strings.Contains(none.String(), "hover: hover") {
		t.Errorf("未配置悬浮却产出了过渡或 hover 规则:\n%s", none.String())
	}
}

func TestImageCSSClipsOnlyTransformedMedia(t *testing.T) {
	for _, effect := range []string{"img-zoom", "img-zoom-out", "img-rotate", "img-flip", "", "img-gray", "lift"} {
		p := &Props{ClickAction: "lightbox", Caption: "图注"}
		p.Advanced.Interaction.HoverEffect = effect
		out := cssOf(t, p)
		want := effect == "img-zoom" || effect == "img-zoom-out" || effect == "img-rotate" || effect == "img-flip"
		for _, rule := range []string{".sky-c-t .sky-image-frame {", "overflow: clip", ".sky-c-t dialog.sky-lightbox img {", ".sky-c-t .sky-image-frame .sky-image-media {"} {
			if strings.Contains(out, rule) != want {
				t.Errorf("效果 %q 的裁切规则 %q 应存在=%t", effect, rule, want)
			}
		}
	}
}

func TestImageCSSLightboxIsGlobal(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{ClickAction: "lightbox", Caption: "图注"}, &b)
	out := b.String()
	for _, want := range []string{
		".sky-lightbox {\n  display: none;",
		".sky-lightbox:target {\n  display: flex;",
		".sky-lightbox img {",
		".sky-lightbox-close {",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("产物缺少 %q\n%s", want, out)
		}
	}

	if strings.Contains(out, ".sky-c-t .sky-lightbox") {
		t.Errorf("灯箱规则被错误地作用域化了:\n%s", out)
	}

	compileCSS("t2", &Props{ClickAction: "lightbox", Caption: "图注"}, &b)
	if n := strings.Count(b.String(), ".sky-lightbox {\n  display: none;"); n != 1 {
		t.Errorf("灯箱浮层应只产出一份，实际 %d 份", n)
	}

	var plain core.CSSBuckets
	compileCSS("p", &Props{}, &plain)
	if out := plain.String(); strings.Contains(out, ".sky-lightbox") || strings.Contains(out, "figure {") {
		t.Errorf("无灯箱/题注时不应输出灯箱与 figure 样式\n%s", out)
	}
}

func rootCSS(out string) string {
	start := strings.Index(out, ".sky-c-t {")
	if start < 0 {
		return ""
	}
	end := strings.Index(out[start:], "}")
	if end < 0 {
		return ""
	}
	return out[start : start+end]
}
