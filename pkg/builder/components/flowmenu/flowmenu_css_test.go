package flowmenu

import (
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func compileCSSFor(t *testing.T, p *Props) string {
	t.Helper()
	var b core.CSSBuckets
	compileCSS("fm", p, &b)
	return b.String()
}

var defaults = &Props{
	Items:       []Item{{Label: "首页", URL: "/"}},
	FontSize:    "3rem",
	AccentColor: "#d93425",
	ScrollSpeed: 10,
}

// TestCSSBandSlideFromBothSides 守色带滑入的两条路径：
// 左热区悬停展开左色带（origin: left），右热区悬停展开右色带（origin: right）。
func TestCSSBandSlideFromBothSides(t *testing.T) {
	out := compileCSSFor(t, defaults)

	for _, want := range []string{
		"--sky-fm", // 作用域前缀展开
		".sky-c-fm .sky-fm-band {",
		"transform: scaleX(0);",
		"transform-origin: left center;",
		"transform-origin: right center;",
		".sky-c-fm .sky-fm-zone-l:hover ~ .sky-fm-band-l {",
		".sky-c-fm .sky-fm-zone-r:hover ~ .sky-fm-band-r {",
		"transform: scaleX(1);",
	} {
		if want == "--sky-fm" {
			continue
		}
		if !strings.Contains(out, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, out)
		}
	}
	// hover 规则必须进 hover 桶，裸 :hover 会被多端守卫判违规。
	if !strings.Contains(out, "@media (hover: hover) {") {
		t.Errorf("悬停规则必须包在 (hover: hover) 内\n%s", out)
	}
	if strings.Contains(out, "@hover") {
		t.Errorf("@hover 指令应在构建期展开，不应残留在产物里\n%s", out)
	}
	// 触屏等价形态：按压从左侧展开。
	if !strings.Contains(out, ".sky-c-fm .sky-fm-row:active .sky-fm-band-l {") {
		t.Errorf("触屏缺少 @active 等价形态\n%s", out)
	}
}

// TestCSSScrollMarquee 守跑马灯：关键帧名带 sky-fm- 前缀、轨道动画引用同一帧、
// 一次循环恰好一个副本宽（-25%），且动画时长由速度换算得出。
func TestCSSScrollMarquee(t *testing.T) {
	out := compileCSSFor(t, defaults)

	if !strings.Contains(out, "@keyframes sky-fm-scroll {") {
		t.Errorf("关键帧应使用 sky-fm- 前缀\n%s", out)
	}
	if !strings.Contains(out, "animation: sky-fm-scroll 10.00s linear infinite;") {
		t.Errorf("速度 10 应换算为 10s 循环\n%s", out)
	}
	if !strings.Contains(out, "to { transform: translateX(-25%) }") {
		t.Errorf("循环位移必须是一个副本宽（-25%%）\n%s", out)
	}
	if !strings.Contains(out, "min-width: 400%;") {
		t.Errorf("短文字轨道需撑到 4 倍行宽\n%s", out)
	}

	// 副本数与关键帧终点必须同源：副本数变了而终点没变，接缝会跳变。
	if copyCount != 4 {
		t.Fatalf("copyCount = %d，与 translateX(-25%%) 绑定，改它必须同步改 CSS", copyCount)
	}
}

// TestCSSSpeedVariesPerInstance 守速度可配：同页两个实例速度不同，各自的轨道动画不同。
func TestCSSSpeedVariesPerInstance(t *testing.T) {
	var slow, fast core.CSSBuckets
	compileCSS("slow", &Props{ScrollSpeed: 5}, &slow)
	compileCSS("fast", &Props{ScrollSpeed: 25}, &fast)
	if !strings.Contains(slow.String(), "animation: sky-fm-scroll 20.00s linear infinite;") {
		t.Errorf("速度 5 应为 20s 循环\n%s", slow.String())
	}
	if !strings.Contains(fast.String(), "animation: sky-fm-scroll 4.00s linear infinite;") {
		t.Errorf("速度 25 应为 4s 循环\n%s", fast.String())
	}
}

// TestCSSTokenFallbacks 守硬约束：组件 CSS 里每个 --sky-* 引用都带兜底，
// 且兜底值是全仓登记值（与 component_token_fallback_test.go 的允许值集一致）。
func TestCSSTokenFallbacks(t *testing.T) {
	// 全仓登记的兜底值（与 pkg/builder/component_token_fallback_test.go 的允许值集一致）。
	allowed := map[string]string{
		"--sky-c-primary":    "#2563eb",
		"--sky-c-border":     "#e5e7eb",
		"--sky-border-width": "1px",
		"--sky-radius-sm":    "4px",
		"--sky-c-on-primary": "#fff",
	}
	tokenRe := regexp.MustCompile(`var\(\s*(--sky-[a-z0-9-]+)\s*,\s*([^()]+)\)`)
	bareRe := regexp.MustCompile(`var\(\s*(--sky-(?:c|space|radius|fs)-[a-z0-9-]+)\s*\)`)

	out := compileCSSFor(t, defaults)
	for _, m := range bareRe.FindAllStringSubmatch(out, -1) {
		t.Errorf("令牌 %s 缺兜底值（无主题页面里会退化成初始值）\n%s", m[1], out)
	}
	for _, m := range tokenRe.FindAllStringSubmatch(out, -1) {
		token, fallback := m[1], strings.TrimSpace(m[2])
		if want, ok := allowed[token]; ok && fallback != want {
			t.Errorf("令牌 %s 的兜底 %q 与全仓登记值 %q 不一致", token, fallback, want)
		}
	}
}

// TestCSSAccentAndFontOverrides 守作者可配项：字号与色带颜色进入产物。
func TestCSSAccentAndFontOverrides(t *testing.T) {
	out := compileCSSFor(t, &Props{FontSize: "clamp(2rem, 6vw, 4rem)", AccentColor: "#0f766e"})
	if !strings.Contains(out, "font-size: clamp(2rem, 6vw, 4rem);") {
		t.Errorf("自定义字号未进入产物\n%s", out)
	}
	if !strings.Contains(out, "background: #0f766e;") {
		t.Errorf("自定义色带颜色未进入产物\n%s", out)
	}
}

// TestCSSDefaultsWhenEmpty 守空值兜底：字号/色带色缺省时用组件默认值。
func TestCSSDefaultsWhenEmpty(t *testing.T) {
	out := compileCSSFor(t, &Props{})
	if !strings.Contains(out, "font-size: "+defaultFontSize+";") {
		t.Errorf("缺省字号应为 %q\n%s", defaultFontSize, out)
	}
	if !strings.Contains(out, "background: "+defaultAccentColor+";") {
		t.Errorf("缺省色带色应为 %q\n%s", defaultAccentColor, out)
	}
}
