package slider

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// ruleOf 取出输出里某个选择器整行精确匹配的规则体。
// 精确匹配选择器而不是 strings.Contains：.sky-slider-arrow 是
// .sky-slider-arrow-icon 的前缀，Contains 会串味到别的规则块上。
func ruleOf(t *testing.T, out, selector string) string {
	t.Helper()
	lines := strings.Split(out, "\n")
	want := selector + " {"
	for i, line := range lines {
		if strings.TrimSpace(line) != want {
			continue
		}
		var body []string
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "}" {
				return strings.Join(body, "\n")
			}
			body = append(body, strings.TrimSpace(lines[j]))
		}
	}
	t.Fatalf("产物里找不到规则 %q：\n%s", selector, out)
	return ""
}

// declsOf 把规则体切成声明列表（保留顺序，去掉空行）。
func declsOf(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func hasDecl(body, decl string) bool {
	for _, d := range declsOf(body) {
		if d == decl {
			return true
		}
	}
	return false
}

// TestSliderArrowsOutsideScrollContainer 守「箭头与圆点不在滚动容器里」。
//
// 这是「切换按钮只有第一屏有」的结构根因：绝对定位若挂在滚动容器内部，
// 会随内容一起位移（浏览器实测滚到第 2 屏后 data-next 的 x 变成 -60..-20）。
// 判据是三件事同时成立：viewport 包住 track、两个箭头都在 viewport 闭合之后、
// 圆点也在 viewport 闭合之后。
func TestSliderArrowsOutsideScrollContainer(t *testing.T) {
	tpl := sliderTemplate
	viewportAt := strings.Index(tpl, "sky-slider-viewport")
	if viewportAt < 0 {
		t.Fatalf("模板没有滚动容器 .sky-slider-viewport：\n%s", tpl)
	}
	if !strings.Contains(tpl, `class="sky-slider-viewport" data-viewport="1"`) {
		t.Errorf("viewport 缺少 data-viewport 标记（enhance.js 靠它取滚动目标）：\n%s", tpl)
	}
	trackAt := strings.Index(tpl, "sky-slider-track")
	if trackAt < viewportAt {
		t.Fatalf("viewport 没有包住轨道：\n%s", tpl)
	}

	// viewport 的闭合点：viewport 开标签之后第一处「轨道闭合 + viewport 闭合」。
	closing := strings.Index(tpl[viewportAt:], "</div></div>")
	if closing < 0 {
		t.Fatalf("找不到 viewport 的闭合位置：\n%s", tpl)
	}
	viewportEnd := viewportAt + closing

	for _, sel := range []string{"data-prev", "data-next", `include "slider_pagination"`} {
		at := strings.Index(tpl, sel)
		if at < 0 {
			t.Fatalf("模板缺少 %s：\n%s", sel, tpl)
		}
		if at < viewportEnd {
			t.Errorf("%s 落在滚动容器内部（会随内容滚出视口）：\n%s", sel, tpl)
		}
	}
}

// TestSliderCSSDefaultsComeFromVarFallback 守默认值只有一处来源：
// Props 全空时不产出任何 --sky-slider-* 声明，尺寸/颜色全部由 var() 的第二个参数兜底。
func TestSliderCSSDefaultsComeFromVarFallback(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{}, &b)
	out := b.String()

	root := ruleOf(t, out, ".sky-c-t")
	for _, leaked := range []string{"--sky-slider-arrow-size", "--sky-slider-arrow-bg", "--sky-slider-dot-size", "--sky-slider-dot-gap"} {
		if strings.Contains(root, leaked) {
			t.Errorf("Props 为空时根规则不该产出 %s（空声明应整条省略）：\n%s", leaked, root)
		}
	}

	arrow := ruleOf(t, out, ".sky-c-t .sky-slider-arrow")
	for _, want := range []string{
		"width: var(--sky-slider-arrow-size, 40px);",
		"height: var(--sky-slider-arrow-size, 40px);",
		"border-radius: var(--sky-slider-arrow-radius, 999px);",
		"background: var(--sky-slider-arrow-bg, var(--sky-c-surface, #fff));",
		"color: var(--sky-slider-arrow-fg, currentColor);",
	} {
		if !hasDecl(arrow, want) {
			t.Errorf("箭头规则缺少 %q：\n%s", want, arrow)
		}
	}

	dots := ruleOf(t, out, ".sky-c-t .sky-slider-dots")
	if !hasDecl(dots, "gap: var(--sky-slider-dot-gap, var(--sky-space-3, 6px));") {
		t.Errorf("圆点容器缺少间距兜底：\n%s", dots)
	}

	dot := ruleOf(t, out, ".sky-c-t .sky-slider-dot")
	for _, want := range []string{
		"width: var(--sky-slider-dot-size, 8px);",
		"height: var(--sky-slider-dot-size, 8px);",
		"background: var(--sky-slider-dot-bg, rgba(0,0,0,.25));",
	} {
		if !hasDecl(dot, want) {
			t.Errorf("圆点规则缺少 %q：\n%s", want, dot)
		}
	}
	active := ruleOf(t, out, ".sky-c-t .sky-slider-dot.is-active")
	if !hasDecl(active, "background: var(--sky-slider-dot-active, currentColor);") {
		t.Errorf("选中圆点缺少变量：\n%s", active)
	}
}

// TestSliderCSSStyleVarsEmitted 守配置真的落到自定义属性上。
func TestSliderCSSStyleVarsEmitted(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{
		ArrowSize:      56,
		ArrowRadius:    12,
		ArrowBg:        "#123456",
		ArrowColor:     "#abcdef",
		DotSize:        12,
		DotGap:         14,
		DotColor:       "rgba(1,2,3,0.4)",
		DotActiveColor: "#ff0000",
	}, &b)

	root := ruleOf(t, b.String(), ".sky-c-t")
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
		if !hasDecl(root, want) {
			t.Errorf("根规则缺少 %q：\n%s", want, root)
		}
	}
}

// TestSliderCSSShapeVariants 守四档箭头与两档圆点的覆盖规则。
func TestSliderCSSShapeVariants(t *testing.T) {
	cases := []struct {
		name  string
		props Props
		want  []string
		ban   []string
	}{
		{
			name:  "square",
			props: Props{ArrowStyle: ArrowSquare},
			want:  []string{"border-radius: 0;", "border: none;"},
			ban:   []string{"box-shadow: none;"},
		},
		{
			name:  "ghost",
			props: Props{ArrowStyle: ArrowGhost},
			want:  []string{"background: transparent;", "border-color: transparent;", "box-shadow: none;"},
			ban:   []string{"border-radius: 0;"},
		},
		{
			name:  "outline",
			props: Props{ArrowStyle: ArrowOutline},
			want:  []string{"background: transparent;"},
			ban:   []string{"box-shadow: none;", "border-color: transparent;"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var b core.CSSBuckets
			compileCSS("t", &c.props, &b)
			out := b.String()
			// 三档覆盖都落在箭头选择器上，取最后一个同名规则块（追加在基础规则之后）。
			idx := strings.LastIndex(out, ".sky-c-t .sky-slider-arrow {")
			if idx < 0 {
				t.Fatalf("产物缺少箭头规则：\n%s", out)
			}
			body := ruleOf(t, out[idx:], ".sky-c-t .sky-slider-arrow")
			for _, want := range c.want {
				if !hasDecl(body, want) {
					t.Errorf("%s 档缺少 %q：\n%s", c.name, want, body)
				}
			}
			for _, ban := range c.ban {
				if hasDecl(body, ban) {
					t.Errorf("%s 档不该出现 %q：\n%s", c.name, ban, body)
				}
			}
		})
	}

	t.Run("bar", func(t *testing.T) {
		var b core.CSSBuckets
		compileCSS("t", &Props{DotStyle: DotShapeBar}, &b)
		out := b.String()
		idx := strings.LastIndex(out, ".sky-c-t .sky-slider-dot {")
		dot := ruleOf(t, out[idx:], ".sky-c-t .sky-slider-dot")
		for _, want := range []string{
			"width: calc(var(--sky-slider-dot-size, 8px) * 2.5);",
			"height: calc(var(--sky-slider-dot-size, 8px) / 2);",
		} {
			if !hasDecl(dot, want) {
				t.Errorf("短横线档缺少 %q：\n%s", want, dot)
			}
		}
	})
}

// TestSliderArrowOutsidePadsContainer 守 outside 档：内容内缩、箭头占留白。
// 箭头整体留在根节点内，父级 overflow: hidden 也裁不到；把箭头负位移到根外是
// 早先的做法，父级只要裁一次就只剩半个箭头（用户 2026-11-27 反馈）。
func TestSliderArrowOutsidePadsContainer(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{ArrowPosition: ArrowOutside, ArrowSize: 56}, &b)
	out := b.String()

	// 基础规则块在前、outside 覆盖块在后，取最后一个同名规则块。
	rootIdx := strings.LastIndex(out, ".sky-c-t {")
	root := ruleOf(t, out[rootIdx:], ".sky-c-t")
	if !hasDecl(root, "padding-left: calc(var(--sky-slider-arrow-size, 40px) + 8px);") {
		t.Errorf("outside 档要在根节点留出左侧箭头带：\n%s", root)
	}
	if !hasDecl(root, "padding-right: calc(var(--sky-slider-arrow-size, 40px) + 8px);") {
		t.Errorf("outside 档要在根节点留出右侧箭头带：\n%s", root)
	}
	viewportBase := ruleOf(t, out, ".sky-c-t .sky-slider-viewport")
	if !hasDecl(viewportBase, "overflow-x: auto;") {
		t.Errorf("滚动容器应是 viewport：\n%s", viewportBase)
	}
	vpIdx := strings.LastIndex(out, ".sky-c-t .sky-slider-viewport {")
	viewportOutside := ruleOf(t, out[vpIdx:], ".sky-c-t .sky-slider-viewport")
	if !hasDecl(viewportOutside, "margin-left: 0;") || !hasDecl(viewportOutside, "margin-right: 0;") {
		t.Errorf("outside 档的 viewport 要取消负外边距，才能退进留白：\n%s", viewportOutside)
	}

	// outside 的覆盖块追加在基础 left:12px 之后，取最后一个同名规则块。
	idx := strings.LastIndex(out, ".sky-c-t .sky-slider-prev {")
	prev := ruleOf(t, out[idx:], ".sky-c-t .sky-slider-prev")
	if !hasDecl(prev, "left: 4px;") {
		t.Errorf("outside 档的左侧箭头要落在留白带里：\n%s", prev)
	}
}

// TestSliderStyleControlsExposed 守检查器能改到这些样式字段：
// 面板靠 ct tag 生成控件，没有 ct tag 就等于没有入口。
func TestSliderStyleControlsExposed(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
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
	if c := byKey["arrowStyle"]; c.Kind != core.ControlSelect || len(c.Options) != 4 || c.Default != ArrowSolid {
		t.Errorf("箭头样式应是四选一、默认 solid：%+v", c)
	}
	if c := byKey["arrowPosition"]; c.Kind != core.ControlSelect || len(c.Options) != 3 {
		t.Errorf("箭头位置应是三选一：%+v", c)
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

// TestSliderTransparentArrowBackgroundDropsFrame 守「底色透明 = 不要底盘」。
//
// 只把 background 变透明时，边框和 0 2px 8px 的投影还画着一个圆，
// 用户在面板里点了「透明」会觉得设置没生效（2026-11-27 反馈）。
// 口径取完全透明：半透明色仍算有底盘，边框与阴影保留。
func TestSliderTransparentArrowBackgroundDropsFrame(t *testing.T) {
	cases := []struct {
		name string
		bg   string
		want bool
	}{
		{name: "transparent 关键字", bg: "transparent", want: true},
		{name: "rgba 零透明", bg: "rgba(0,0,0,0)", want: true},
		{name: "十六进制零透明", bg: "#ffffff00", want: true},
		{name: "实色", bg: "#ffffff", want: false},
		{name: "半透明", bg: "rgba(0,0,0,.4)", want: false},
		{name: "未设置", bg: "", want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var b core.CSSBuckets
			compileCSS("t", &Props{ArrowBg: c.bg}, &b)
			out := b.String()
			// 覆盖块追加在基础规则之后，取最后一个同名规则块。
			idx := strings.LastIndex(out, ".sky-c-t .sky-slider-arrow {")
			if idx < 0 {
				t.Fatalf("产物缺少箭头规则：\n%s", out)
			}
			body := ruleOf(t, out[idx:], ".sky-c-t .sky-slider-arrow")
			noBorder := hasDecl(body, "border-color: transparent;")
			noShadow := hasDecl(body, "box-shadow: none;")
			if c.want && (!noBorder || !noShadow) {
				t.Errorf("底色 %q 是透明的，边框和阴影都要收掉：\n%s", c.bg, body)
			}
			if !c.want && (noBorder || noShadow) {
				t.Errorf("底色 %q 不是完全透明，不该收掉边框或阴影：\n%s", c.bg, body)
			}
		})
	}
}

func TestSliderBottomControlsAndProgress(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{
		PerView:       PerView{Desktop: 3, Tablet: 2, Mobile: 1},
		Peek:          "80px",
		ArrowPosition: ArrowBottom,
		DotStyle:      DotShapeProgress,
	}, &b)
	out := b.String()
	for _, want := range []string{
		"flex: 0 0 calc((100% - 80px) / 3);",
		"flex: 0 0 calc((100% - 80px) / 2);",
		"flex: 0 0 100.0000%;",
		".sky-c-t .sky-slider-progress {",
		".sky-c-t .sky-slider-progress-fill {",
		".sky-c-t .sky-slider-controls {",
		".sky-c-t .sky-slider-controls .sky-slider-arrows {",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("底部控制栏/进度条/露边产物缺少 %q：\n%s", want, out)
		}
	}
	v := BuildView("n1", 4, &Props{ShowArrows: true, ShowDots: true, ArrowPosition: ArrowBottom, DotStyle: DotShapeProgress})
	if !v.ArrowBottom || !v.IsProgress {
		t.Fatalf("BuildView 未开启 ArrowBottom / IsProgress: %+v", v)
	}
	attrs, _ := v.DeclareFeatures()
	if !strings.Contains(strings.Join(attrs, ","), "data-progress") {
		t.Fatalf("进度条特性未声明 data-progress: %v", attrs)
	}
}
