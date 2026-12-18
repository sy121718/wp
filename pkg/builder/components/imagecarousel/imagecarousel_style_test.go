package imagecarousel_test

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/components/imagecarousel"
	core "go_wp/pkg/builder/core"
)

// cssRuleSuffix 取以 suffix 结尾的选择器的**最后一个**规则体：
// 形态覆盖块（square / ghost / outline / bar）追加在基础规则之后，
// 取最后一个才拿得到真正生效的声明。前缀是 .sky-c-<hash>，用后缀匹配避开它。
func cssRuleSuffix(t *testing.T, css, suffix string) string {
	t.Helper()
	lines := strings.Split(css, "\n")
	want := suffix + " {"
	start := -1
	for i, line := range lines {
		if strings.HasSuffix(strings.TrimSpace(line), want) {
			start = i
		}
	}
	if start < 0 {
		t.Fatalf("产物里找不到选择器 %q 结尾的规则：\n%s", want, css)
	}
	var body []string
	for j := start + 1; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) == "}" {
			return strings.Join(body, "\n")
		}
		body = append(body, strings.TrimSpace(lines[j]))
	}
	t.Fatalf("规则 %q 没有闭合：\n%s", want, css)
	return ""
}

// cssHasDecl 精确比对一条声明（含分号），避免 strings.Contains 串味。
func cssHasDecl(body, decl string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) == decl {
			return true
		}
	}
	return false
}

// styledProps 在 threeItems 基础上插入样式字段。
func styledProps(extra string) string {
	return strings.Replace(threeItems, `"showArrows"`, extra+`,"showArrows"`, 1)
}

// TestImageCarouselStyleDefaultsComeFromVarFallback 守默认值只有一处来源：
// Props 全空时不产出任何 --sky-slider-* 声明，尺寸/颜色全由 var() 的第二个参数兜底。
func TestImageCarouselStyleDefaultsComeFromVarFallback(t *testing.T) {
	css := compileDoc(t, threeItems).CSS

	for _, leaked := range []string{
		"--sky-slider-arrow-size", "--sky-slider-arrow-radius",
		"--sky-slider-arrow-bg", "--sky-slider-arrow-fg",
		"--sky-slider-dot-size", "--sky-slider-dot-gap",
		"--sky-slider-dot-bg", "--sky-slider-dot-active",
	} {
		if strings.Contains(css, leaked+":") {
			t.Errorf("Props 为空时不该产出 %s 声明（空声明应整条省略）：\n%s", leaked, css)
		}
	}

	arrow := cssRuleSuffix(t, css, " .sky-imgcarousel-arrow")
	for _, want := range []string{
		"width: var(--sky-slider-arrow-size, 40px);",
		"height: var(--sky-slider-arrow-size, 40px);",
		"border-radius: var(--sky-slider-arrow-radius, var(--sky-radius-pill, 999px));",
		"background: var(--sky-slider-arrow-bg, var(--sky-c-surface, #fff));",
		"color: var(--sky-slider-arrow-fg, var(--sky-c-text, #111827));",
	} {
		if !cssHasDecl(arrow, want) {
			t.Errorf("箭头规则缺少 %q：\n%s", want, arrow)
		}
	}

	dots := cssRuleSuffix(t, css, " .sky-ifc-dots")
	if !cssHasDecl(dots, "gap: var(--sky-slider-dot-gap, var(--sky-space-3, 6px));") {
		t.Errorf("圆点容器缺少间距兜底：\n%s", dots)
	}

	dot := cssRuleSuffix(t, css, " .sky-ifc-dot")
	for _, want := range []string{
		"width: var(--sky-slider-dot-size, 8px);",
		"height: var(--sky-slider-dot-size, 8px);",
		"background: var(--sky-slider-dot-bg, rgba(255,255,255,.55));",
	} {
		if !cssHasDecl(dot, want) {
			t.Errorf("圆点规则缺少 %q：\n%s", want, dot)
		}
	}
	active := cssRuleSuffix(t, css, " .sky-ifc-dot.is-active")
	if !cssHasDecl(active, "background: var(--sky-slider-dot-active, var(--sky-c-surface, #fff));") {
		t.Errorf("选中圆点缺少变量：\n%s", active)
	}
}

// TestImageCarouselStyleVarsEmitted 守配置真的落到自定义属性上（变量名与 slider 统一）。
func TestImageCarouselStyleVarsEmitted(t *testing.T) {
	css := compileDoc(t, styledProps(
		`"arrowSize":56,"arrowRadius":12,"arrowBg":"#123456","arrowColor":"#abcdef",`+
			`"dotSize":12,"dotGap":14,"dotColor":"rgba(1,2,3,0.4)","dotActiveColor":"#ff0000"`)).CSS

	for _, want := range []string{
		"--sky-slider-arrow-size: 56px;",
		"--sky-slider-arrow-radius: 12%;",
		"--sky-slider-arrow-bg: #123456;",
		"--sky-slider-arrow-fg: #abcdef;",
		"--sky-slider-dot-size: 12px;",
		"--sky-slider-dot-gap: 14px;",
		"--sky-slider-dot-bg: rgba(1,2,3,0.4);",
		"--sky-slider-dot-active: #ff0000;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("根规则缺少 %q：\n%s", want, css)
		}
	}

	barProgressCSS := compileDoc(t, styledProps(`"autoplay":5,"dotStyle":"bar"`)).CSS
	for _, want := range []string{"--sky-ifc-autoplay: 5s;", "@keyframes sky-ifc-bar-fill", ".sky-ifc-dot.is-active::after"} {
		if !strings.Contains(barProgressCSS, want) {
			t.Errorf("bar 自动播放动态进度条缺少 %q：\n%s", want, barProgressCSS)
		}
	}
}

// TestImageCarouselStyleShapeVariants 守四档箭头与两档圆点的覆盖规则。
func TestImageCarouselStyleShapeVariants(t *testing.T) {
	cases := []struct {
		name  string
		props string
		want  []string
		ban   []string
	}{
		{
			name:  "square",
			props: `"arrowStyle":"square"`,
			want:  []string{"border-radius: 0;", "border: none;"},
			ban:   []string{"box-shadow: none;"},
		},
		{
			name:  "ghost",
			props: `"arrowStyle":"ghost"`,
			want:  []string{"background: transparent;", "border-color: transparent;", "box-shadow: none;"},
			ban:   []string{"border-radius: 0;"},
		},
		{
			name:  "outline",
			props: `"arrowStyle":"outline"`,
			want:  []string{"background: transparent;"},
			ban:   []string{"box-shadow: none;", "border-color: transparent;"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			css := compileDoc(t, styledProps(c.props)).CSS
			body := cssRuleSuffix(t, css, " .sky-imgcarousel-arrow")
			for _, want := range c.want {
				if !cssHasDecl(body, want) {
					t.Errorf("%s 档缺少 %q：\n%s", c.name, want, body)
				}
			}
			for _, ban := range c.ban {
				if cssHasDecl(body, ban) {
					t.Errorf("%s 档不该出现 %q：\n%s", c.name, ban, body)
				}
			}
		})
	}

	t.Run("bar", func(t *testing.T) {
		css := compileDoc(t, styledProps(`"dotStyle":"bar"`)).CSS
		dot := cssRuleSuffix(t, css, " .sky-ifc-dot")
		for _, want := range []string{
			"width: calc(var(--sky-slider-dot-size, 8px) * 2.5);",
			"height: calc(var(--sky-slider-dot-size, 8px) / 2);",
		} {
			if !cssHasDecl(dot, want) {
				t.Errorf("短横线档缺少 %q：\n%s", want, dot)
			}
		}
	})
}

// TestImageCarouselArrowOutsidePosition 守 outside 档：内容内缩、箭头占留白。
// 箭头整体留在根节点内，父级 overflow: hidden 也裁不到。
func TestImageCarouselArrowOutsidePosition(t *testing.T) {
	css := compileDoc(t, styledProps(`"arrowPosition":"outside","arrowSize":56`)).CSS

	root := cssRuleSuffix(t, css, ".sky-c-car")
	if !cssHasDecl(root, "padding-left: calc(var(--sky-slider-arrow-size, 40px) + 8px);") {
		t.Errorf("outside 档要在根节点留出左侧箭头带：\n%s", root)
	}
	if !cssHasDecl(root, "padding-right: calc(var(--sky-slider-arrow-size, 40px) + 8px);") {
		t.Errorf("outside 档要在根节点留出右侧箭头带：\n%s", root)
	}
	prev := cssRuleSuffix(t, css, " .sky-ifc-prev")
	if !cssHasDecl(prev, "left: 4px;") {
		t.Errorf("outside 档的左侧箭头要落在留白带里：\n%s", prev)
	}
	next := cssRuleSuffix(t, css, " .sky-ifc-next")
	if !cssHasDecl(next, "right: 4px;") {
		t.Errorf("outside 档的右侧箭头要落在留白带里：\n%s", next)
	}
}

// TestImageCarouselTransparentArrowBackgroundDropsFrame 守「底色透明 = 不要底盘」：
// 只把 background 变透明时边框与投影还画着一个圆，看着像设置没生效。
func TestImageCarouselTransparentArrowBackgroundDropsFrame(t *testing.T) {
	cases := []struct {
		name string
		bg   string
		want bool
	}{
		{name: "transparent", bg: "transparent", want: true},
		{name: "rgba 零透明", bg: "rgba(0,0,0,0)", want: true},
		{name: "实色", bg: "#ffffff", want: false},
		{name: "半透明", bg: "rgba(0,0,0,.4)", want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			css := compileDoc(t, styledProps(`"arrowBg":"`+c.bg+`"`)).CSS
			// 覆盖块追加在基础规则之后，按后缀取最后一个同名规则块。
			body := cssRuleSuffix(t, css, " .sky-imgcarousel-arrow")
			noBorder := cssHasDecl(body, "border-color: transparent;")
			noShadow := cssHasDecl(body, "box-shadow: none;")
			if c.want && (!noBorder || !noShadow) {
				t.Errorf("底色 %q 是透明的，边框和阴影都要收掉：\n%s", c.bg, body)
			}
			if !c.want && (noBorder || noShadow) {
				t.Errorf("底色 %q 不是完全透明，不该收掉边框或阴影：\n%s", c.bg, body)
			}
		})
	}
}

// TestImageCarouselStyleControlsExposed 守检查器能改到这些样式字段：
// 面板靠 ct tag 生成控件，没有 ct tag 就等于没有入口。
func TestImageCarouselStyleControlsExposed(t *testing.T) {
	controls, err := core.ParseControls(&imagecarousel.Props{})
	if err != nil {
		t.Fatalf("ParseControls: %v", err)
	}
	byKey := map[string]core.Control{}
	for _, c := range controls {
		byKey[c.Key] = c
	}
	for _, key := range []string{
		"arrowSize", "arrowStyle", "arrowBg", "arrowColor", "arrowRadius", "arrowPosition",
		"dotStyle", "dotSize", "dotColor", "dotActiveColor", "dotGap",
	} {
		if _, ok := byKey[key]; !ok {
			t.Errorf("缺少样式控件 %q（ct tag 没写全）：%+v", key, controls)
		}
	}
	if c := byKey["arrowSize"]; c.Kind != core.ControlSlider || c.Min != 8 || c.Max != 80 || c.Default != "40" {
		t.Errorf("箭头尺寸应是 8~80 的滑块、默认 40：%+v", c)
	}
	if c := byKey["arrowStyle"]; c.Kind != core.ControlSelect || len(c.Options) != 4 || c.Default != imagecarousel.ArrowSolid {
		t.Errorf("箭头样式应是四选一、默认 solid：%+v", c)
	}
	if c := byKey["arrowPosition"]; c.Kind != core.ControlSelect || len(c.Options) != 2 {
		t.Errorf("箭头位置应是两选一：%+v", c)
	}
	if c := byKey["dotStyle"]; c.Kind != core.ControlSelect || len(c.Options) != 3 {
		t.Errorf("圆点样式应是三选一：%+v", c)
	}
	for _, key := range []string{"arrowBg", "arrowColor", "dotColor", "dotActiveColor"} {
		if c := byKey[key]; c.Kind != core.ControlColor {
			t.Errorf("%q 应是取色控件：%+v", key, c)
		}
	}
	if c := byKey["dotSize"]; c.Kind != core.ControlSlider || c.Min != 4 || c.Max != 16 || c.Default != "8" {
		t.Errorf("圆点尺寸应是 4~16 的滑块、默认 8：%+v", c)
	}
	if c := byKey["dotGap"]; c.Kind != core.ControlSlider || c.Min != 2 || c.Max != 24 {
		t.Errorf("圆点间距应是 2~24 的滑块：%+v", c)
	}
}
