package imagecarousel_test

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/imagecarousel"
	core "go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// 组件包内测试走真实编译链：只有经过 pkg/builder.Compile，才能证明
// 模板、CSS 桶与增强脚本三件事在同一份产物里对得上。
const componentRoot = "../../../../internal/templates/components"

func compileDoc(t *testing.T, props string) *builder.CompiledPage {
	t.Helper()
	set, err := templates.NewComponentSet(componentRoot)
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"car","type":"core.imagecarousel","props":` + props + `}]}`
	page, err := builder.ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	// 增强脚本的注入依赖基础源（站点公共 enhance.js）；不提供时构建期直接跳过，
	// 轮播在产物里就是死结构 —— 这里必须给，才能验证脚本真的接上了。
	js, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatalf("读取 enhance.js: %v", err)
	}
	compiled, err := builder.Compile(page,
		builder.WithComponentSet(set),
		builder.WithEnhanceSource(js))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return compiled
}

const threeItems = `{"items":[
	{"url":"https://example.com/1.png","alt":"一","title":"第一张","subtitle":"副标题"},
	{"url":"https://example.com/2.png","alt":"二","title":"第二张"},
	{"url":"https://example.com/3.png","alt":"三","title":"第三张"}
],"showArrows":true,"showDots":true}`

func withCaptionMode(mode string) string {
	return strings.Replace(threeItems, `"showArrows"`, `"captionMode":"`+mode+`","showArrows"`, 1)
}

// TestRendersCarouselContract 守脚本赖以工作的 DOM 契约。
// 同时守两条互斥：本组件不再复用 core.slider 的脚本，产物里不能出现
// [data-slider] / [data-track]，否则两套轮播实现会在同一页上抢同一批元素。
func TestRendersCarouselContract(t *testing.T) {
	out := compileDoc(t, threeItems).HTML

	for _, want := range []string{
		`data-imgcarousel="car"`,
		`data-effect="slide"`,
		`data-step="1"`,
		`data-total="3"`,
		`data-imgcarousel-track="1"`,
		`class="sky-ifc-slide"`,
		`id="sky-slide-car-0"`,
		`data-prev="1"`,
		`data-next="1"`,
		`class="sky-ifc-dot"`,
		`href="#sky-slide-car-2"`,
		`tabindex="0"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("产物缺少 %q：\n%s", want, out)
		}
	}
	for _, deny := range []string{"data-slider=", "data-track=", "sky-slider-track", "sky-slider-dot"} {
		if strings.Contains(out, deny) {
			t.Fatalf("产物不该再出现 core.slider 的标记 %q —— 两套脚本会抢同一批元素：\n%s", deny, out)
		}
	}
	if got := strings.Count(out, `class="sky-ifc-slide"`); got != 3 {
		t.Fatalf("应有 3 屏，实际 %d 屏", got)
	}
	if got := strings.Count(out, `class="sky-ifc-dot"`); got != 3 {
		t.Fatalf("应有 3 个圆点，实际 %d 个", got)
	}
	// slide 模式轨道参与普通流，不需要占位副本。
	if strings.Contains(out, "sky-ifc-sizer") {
		t.Errorf("slide 模式不该输出占位副本：\n%s", out)
	}
}

// TestFirstSlideIsLCP 守首屏图片的加载优先级：\n// 轮播里只有第一张可能出现在首屏，其余必须惰性加载，否则三张图一起抢带宽。
func TestFirstSlideIsLCP(t *testing.T) {
	out := compileDoc(t, threeItems).HTML

	splitAt := strings.Index(out, `id="sky-slide-car-1"`)
	if splitAt < 0 {
		t.Fatalf("产物里找不到第二屏：\n%s", out)
	}
	first, rest := out[:splitAt], out[splitAt:]
	if !strings.Contains(first, `loading="eager"`) {
		t.Errorf("第一张应为 eager：\n%s", first)
	}
	if !strings.Contains(first, `fetchpriority="high"`) {
		t.Errorf("第一张应带 fetchpriority=high（LCP 候选）：\n%s", first)
	}
	if strings.Contains(rest, `loading="eager"`) || strings.Contains(rest, `fetchpriority="high"`) {
		t.Errorf("第二张之后不应抢占加载优先级：\n%s", rest)
	}
	if got := strings.Count(out, `loading="lazy"`); got != 2 {
		t.Errorf("后两张应惰性加载，实际 lazy 数量 %d", got)
	}
}

// TestEmptyLinkAndButtonOmitted 守「没填就不输出」：\n// 空链接不该产出空 href，空按钮文字不该产出空按钮。
func TestEmptyLinkAndButtonOmitted(t *testing.T) {
	out := compileDoc(t, threeItems).HTML
	if strings.Contains(out, `<a class="sky-ifc-slide"`) {
		t.Errorf("没填链接时不应把整屏包成 a：\n%s", out)
	}
	if strings.Contains(out, "sky-imgcarousel-btn") {
		t.Errorf("没填按钮文字时不应输出按钮：\n%s", out)
	}

	withLink := compileDoc(t, `{"items":[{"url":"https://example.com/1.png","link":"https://example.com/a","linkTarget":"_blank","buttonText":"了解更多","title":"标题"}]}`).HTML
	for _, want := range []string{
		`<a class="sky-ifc-slide" id="sky-slide-car-0" data-index="0" data-wb-path="items[0]" href="https://example.com/a" target="_blank" rel="noopener">`,
		`<span class="sky-imgcarousel-btn">了解更多</span>`,
	} {
		if !strings.Contains(withLink, want) {
			t.Fatalf("产物缺少 %q：\n%s", want, withLink)
		}
	}
	// 整屏已经是链接，按钮不能是嵌套的 a（HTML 不允许，浏览器会拆开 DOM）。
	if strings.Contains(withLink, `<a class="sky-imgcarousel-btn"`) {
		t.Errorf("整屏链接内不应再嵌 a 按钮：\n%s", withLink)
	}
}

// TestCaptionModes 守三种图注落位：压图走绝对定位 + 渐变遮罩，图下方回普通流。
func TestCaptionModes(t *testing.T) {
	overlay := compileDoc(t, threeItems).CSS
	if !strings.Contains(overlay, ".sky-c-car .sky-imgcarousel-caption {") {
		t.Fatalf("缺少图注规则块：\n%s", overlay)
	}
	if !strings.Contains(overlay, "position: absolute;") {
		t.Errorf("压图模式应为绝对定位：\n%s", overlay)
	}
	if !strings.Contains(overlay, "linear-gradient(transparent, rgba(0,0,0,0.55))") {
		t.Errorf("压图模式缺少渐变遮罩：\n%s", overlay)
	}

	below := compileDoc(t, withCaptionMode("below")).CSS
	if !strings.Contains(below, "position: static;") {
		t.Errorf("图下方模式应为普通流（position: static）：\n%s", below)
	}
	if strings.Contains(below, "linear-gradient(transparent") {
		t.Errorf("图下方模式不该再画遮罩：\n%s", below)
	}

	none := compileDoc(t, withCaptionMode("none"))
	if strings.Contains(none.HTML, "sky-imgcarousel-caption") {
		t.Errorf("captionMode=none 时不应输出图注容器：\n%s", none.HTML)
	}
}

// TestPerViewBreakpoints 守每屏张数的三端断点：0 表示沿用上一档，整段不产出。
// 每屏张数只以 CSS 变量下发（--sky-ifc-pv），脚本读同一个变量算页数。
func TestPerViewBreakpoints(t *testing.T) {
	doc := compileDoc(t, `{"items":[{"url":"https://example.com/1.png"}],"perView":{"desktop":2,"tablet":1}}`)
	for _, want := range []string{
		"--sky-ifc-pv: 2;",
		"--sky-ifc-pv: 1;",
		"@media (max-width: 1024px)",
	} {
		if !strings.Contains(doc.CSS, want) {
			t.Errorf("产物缺少 %q：\n%s", want, doc.CSS)
		}
	}
	// 每屏宽度由变量换算，不再写死 flex-basis 百分比。
	if !strings.Contains(doc.CSS, "flex: 0 0 calc(100% / var(--sky-ifc-pv, 1));") {
		t.Errorf("每屏宽度应由 --sky-ifc-pv 换算：\n%s", doc.CSS)
	}
}

// TestEnhanceScriptInjectedOnce 守「页面上只有一套轮播脚本」：\n// 本组件注册自己的 block（Feats: data-imgcarousel），core.slider 的那份
// 只认 data-slider，两者不该同时出现在同一页。
func TestEnhanceScriptInjectedOnce(t *testing.T) {
	cp := compileDoc(t, threeItems)
	out, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatalf("RenderDocument: %v", err)
	}
	if !strings.Contains(out, `runSiteEnhancements([[initImageCarousels,"[data-imgcarousel]"]])`) {
		t.Fatalf("增强脚本没有初始化 initImageCarousels —— 轮播在产物里是死结构")
	}
	if got := strings.Count(out, "function initImageCarousels"); got != 1 {
		t.Fatalf("轮播脚本被注入 %d 份，应恰好 1 份", got)
	}
	if strings.Contains(out, "initSliders") {
		t.Fatalf("不该同时注入 core.slider 的脚本")
	}
}

// TestEffectsRender 守 10 档效果的渲染契约，以及两条与脚本模型绑定的判据：\n//   - 非 slide 档必须输出占位副本（绝对定位的屏不撑高度）；
//   - 非 slide 档不许带 data-slider（那是 core.slider 的脚本入口）。
func TestEffectsRender(t *testing.T) {
	effects := []string{"slide", "fade", "zoom", "cube", "flip", "coverflow", "parallax", "stack", "iris", "blinds"}
	for _, e := range effects {
		t.Run(e, func(t *testing.T) {
			props := `{"effect":"` + e + `","items":[{"url":"https://example.com/1.png","alt":"一"},{"url":"https://example.com/2.png","alt":"二"}]}`
			out := compileDoc(t, props).HTML
			if !strings.Contains(out, `data-effect="`+e+`"`) {
				t.Fatalf("产物缺少 data-effect=%q：\n%s", e, out)
			}
			if e == "slide" {
				if strings.Contains(out, "sky-ifc-sizer") {
					t.Errorf("slide 档不该输出占位副本：\n%s", out)
				}
				return
			}
			if !strings.Contains(out, `class="sky-ifc-sizer"`) {
				t.Errorf("%s 档应输出占位副本（绝对定位的屏不撑视口高度）：\n%s", e, out)
			}
			if strings.Contains(out, "data-slider=") {
				t.Errorf("%s 档不该带 data-slider：\n%s", e, out)
			}
			css := compileDoc(t, `{"effect":"`+e+`","items":[{"url":"https://example.com/1.png"}]}`).CSS
			if !strings.Contains(css, `[data-effect="`+e+`"]`) {
				t.Errorf("%s 档缺少对应样式规则：\n%s", e, css)
			}
		})
	}
}

// TestStackedEffectsDegradeToSlide 守兼容矩阵的降级：\n// cube / flip / coverflow / stack / parallax 只能是单张，多张同屏时按 slide 渲染
// （不静默改用户选的效果值，只改渲染行为）。
func TestStackedEffectsDegradeToSlide(t *testing.T) {
	for _, e := range []string{"cube", "flip", "coverflow", "stack", "parallax"} {
		t.Run(e, func(t *testing.T) {
			props := `{"effect":"` + e + `","perView":{"desktop":3},"items":[{"url":"https://example.com/1.png"},{"url":"https://example.com/2.png"},{"url":"https://example.com/3.png"}]}`
			out := compileDoc(t, props).HTML
			if !strings.Contains(out, `data-effect="slide"`) {
				t.Fatalf("PerView=3 时 %s 应降级为 slide：\n%s", e, out)
			}
		})
	}
	// A 类多张同屏不降级：fade 仍然是 fade，只是过渡作用于整页。
	out := compileDoc(t, `{"effect":"fade","perView":{"desktop":3},"items":[{"url":"https://example.com/1.png"}]}`).HTML
	if !strings.Contains(out, `data-effect="fade"`) {
		t.Fatalf("fade 是多张可用的效果，不该降级：\n%s", out)
	}
}

// TestDotsFollowStep 守分页：圆点数由「每屏一张」的最大页数决定（窄屏才用满），
// 上界之外不再生成 —— 脚本按当前断点的真实页数隐藏多余的。
func TestDotsFollowStep(t *testing.T) {
	cases := []struct {
		name  string
		props string
		dots  int
	}{
		{"单张逐页", `{"items":[{"url":"https://a/1.png"},{"url":"https://a/2.png"},{"url":"https://a/3.png"}]}`, 3},
		{"三张一屏逐张推进", `{"perView":{"desktop":3},"items":[{"url":"https://a/1.png"},{"url":"https://a/2.png"},{"url":"https://a/3.png"},{"url":"https://a/4.png"},{"url":"https://a/5.png"}]}`, 3},
		{"三张一屏一次切三张", `{"perView":{"desktop":3},"slidesToScroll":3,"items":[{"url":"https://a/1.png"},{"url":"https://a/2.png"},{"url":"https://a/3.png"},{"url":"https://a/4.png"},{"url":"https://a/5.png"}]}`, 2},
		{"六张一屏一次切三张", `{"perView":{"desktop":3},"slidesToScroll":3,"items":[{"url":"https://a/1.png"},{"url":"https://a/2.png"},{"url":"https://a/3.png"},{"url":"https://a/4.png"},{"url":"https://a/5.png"},{"url":"https://a/6.png"}]}`, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := compileDoc(t, c.props).HTML
			if got := strings.Count(out, `class="sky-ifc-dot"`); got != c.dots {
				t.Fatalf("圆点数应为 %d，实际 %d：\n%s", c.dots, got, out)
			}
		})
	}
}

// TestReducedMotionComesFromTheme 守减少动效的落点：\n// 组件样式模板只允许 max-width 断点，所以 prefers-reduced-motion 由站点主题的
// 全局规则统一压掉动画时长；这里断言那条全局规则真的在产物里。
func TestReducedMotionComesFromTheme(t *testing.T) {
	cp := compileDoc(t, threeItems)
	out, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatalf("RenderDocument: %v", err)
	}
	for _, want := range []string{
		"prefers-reduced-motion: reduce",
		"transition-duration: 0.01ms !important",
		"animation-duration: 0.01ms !important",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("产物缺少减少动效的全局规则 %q", want)
		}
	}
}

// TestValidateRejectsInvalidValues 守属性校验：非法枚举与越界值必须在编译期报错，
// 而不是渲染出一个静默失真的轮播。
func TestValidateRejectsInvalidValues(t *testing.T) {
	long := strings.Repeat("长", 121)
	cases := []struct{ name, props string }{
		{"没有图片", `{"items":[]}`},
		{"图片地址非法", `{"items":[{"url":"javascript:alert(1)"}]}`},
		{"图片地址为空", `{"items":[{"url":""}]}`},
		{"链接非法", `{"items":[{"url":"https://a/b.png","link":"javascript:x"}]}`},
		{"打开方式非法", `{"items":[{"url":"https://a/b.png","linkTarget":"_self"}]}`},
		{"每屏张数超界", `{"items":[{"url":"https://a/b.png"}],"perView":{"desktop":9}}`},
		{"切换效果非法", `{"items":[{"url":"https://a/b.png"}],"effect":"spin"}`},
		{"一次切换张数超界", `{"items":[{"url":"https://a/b.png"}],"slidesToScroll":9}`},
		{"宽高比非法", `{"items":[{"url":"https://a/b.png"}],"aspectRatio":"7:3"}`},
		{"填充方式非法", `{"items":[{"url":"https://a/b.png"}],"objectFit":"stretch"}`},
		{"图注位置非法", `{"items":[{"url":"https://a/b.png"}],"captionMode":"sideways"}`},
		{"图注对齐非法", `{"items":[{"url":"https://a/b.png"}],"captionAlign":"justify"}`},
		{"自动播放越界", `{"items":[{"url":"https://a/b.png"}],"autoplay":500}`},
		{"标题过长", `{"items":[{"url":"https://a/b.png","title":"` + long + `}]}`},
	}

	w := imagecarousel.Widget
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			node := &core.Node{ID: "car", Type: "core.imagecarousel", Props: json.RawMessage(c.props)}
			if err := w.Validate(node, map[string]bool{}); err == nil {
				t.Fatalf("非法属性应被拒绝：%s", c.props)
			}
		})
	}

	node := &core.Node{ID: "car", Type: "core.imagecarousel", Props: json.RawMessage(threeItems)}
	if err := w.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("合法属性不应报错：%v", err)
	}
}

// TestControlsExposeEffectAndStep 守检查器能改到这两个新字段：\n// 面板靠 ct tag 生成控件，没有标签就等于没有入口。
func TestControlsExposeEffectAndStep(t *testing.T) {
	controls, err := core.ParseControls(&imagecarousel.Props{})
	if err != nil {
		t.Fatalf("ParseControls: %v", err)
	}
	byKey := map[string]core.Control{}
	for _, c := range controls {
		byKey[c.Key] = c
	}
	effect, ok := byKey["effect"]
	if !ok {
		t.Fatalf("缺少切换效果控件：%+v", controls)
	}
	if effect.Kind != core.ControlSelect || effect.Default != "slide" || len(effect.Options) != 10 {
		t.Errorf("切换效果应是带 10 个选项、默认 slide 的 select：%+v", effect)
	}
	if effect.Help == "" {
		t.Errorf("切换效果应带 help 说明多张时的降级：%+v", effect)
	}

	step, ok := byKey["slidesToScroll"]
	if !ok {
		t.Fatalf("缺少一次切换张数控件：%+v", controls)
	}
	if step.Kind != core.ControlSlider || step.Min != 1 || step.Max != 6 || step.Default != "1" {
		t.Errorf("一次切换张数应是 1~6 的滑块：%+v", step)
	}
}

func TestMobilePicture(t *testing.T) {
	const media = `<source media="(max-width: 767px)" srcset="https://example.com/small.jpg">`
	for _, test := range []struct {
		effect  string
		sources int
	}{{"slide", 1}, {"fade", 2}} {
		props := `{"effect":"` + test.effect + `","items":[{"url":"https://example.com/full.jpg","mobileUrl":"https://example.com/small.jpg"},{"url":"https://example.com/large.jpg"}]}`
		html := compileDoc(t, props).HTML
		if strings.Count(html, media) != test.sources || strings.Count(html, "<picture") != test.sources || strings.Count(html, `src="https://example.com/full.jpg"`) != test.sources || !strings.Contains(html, `src="https://example.com/large.jpg"`) {
			t.Errorf("%s 响应式图片或占位图未按设备切换", test.effect)
		}
	}
	for _, invalid := range []string{"//evil.org/one.jpg", "https://u:p@example.org/a.png", "javascript:alert(1)", "data:image/png;base64,AA", "/safe.jpg,https://evil.org/a.png", "/x.jpg 2x", "#jump"} {
		node := &core.Node{ID: "car", Type: imagecarousel.Type, Props: json.RawMessage(`{"items":[{"url":"https://example.com/a.jpg","mobileUrl":"` + invalid + `"}]}`)}
		if imagecarousel.Widget.Validate(node, map[string]bool{}) == nil {
			t.Errorf("手机图片未拦截 %q", invalid)
		}
	}
}
