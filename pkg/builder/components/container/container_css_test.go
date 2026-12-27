package container

import (
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func containerCSSFor(p *Props) string {
	var b core.CSSBuckets
	compileCSS("t", p, &b)
	core.CompileAdvanced("t", &p.Advanced, &b)
	return b.String()
}

func TestContainerCSSEmptyPropsCreateContainingBlock(t *testing.T) {
	if out := containerCSSFor(&Props{Tag: "div"}); strings.TrimSpace(out) != ":where(.sky-c-t) {\n  position: relative;\n}" {
		t.Errorf("空容器只建立几何包含块，got:\n%s", out)
	}
}

func TestContainerCSSSlidesKeyframesFollowCount(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Visual.BgSlides = ResponsiveSlides{Desktop: []string{"a.png", "b.png", "c.png"}}
	out := containerCSSFor(p)

	for _, want := range []string{
		"@keyframes sky-bg-fade-d-3 {",
		"  29% { opacity: 1 }",
		"  33% { opacity: 0 }",
		"animation: sky-bg-fade-d-3 18s ease-in-out infinite;",
		".sky-c-t .sky-bg-layer-desktop .sky-bg-slide:nth-child(3) {\n  animation-delay: 12s;\n}",

		":where(.sky-c-t) {\n  position: relative;\n}",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %q:\n%s", want, out)
		}
	}
	if got := strings.Count(out, "animation-delay: "); got != 3 {
		t.Errorf("逐张延迟条数应为 3（条数随张数变化），got %d:\n%s", got, out)
	}
	if strings.Contains(out, "{{") {
		t.Errorf("产物里留下了未展开的变量占位:\n%s", out)
	}
}

func TestContainerCSSSlideIntervalFallback(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"", "12s"}, {"abc", "12s"}, {"0", "12s"}, {"120", "12s"},
		{"10s", "20s"}, {"10", "20s"},
	} {
		p := &Props{Tag: "div"}
		p.Visual.BgSlides = ResponsiveSlides{Desktop: []string{"a.png", "b.png"}}
		p.Visual.BgSlideInterval = tc.raw
		want := "animation: sky-bg-fade-d-2 " + tc.want + " ease-in-out infinite;"
		if out := containerCSSFor(p); !strings.Contains(out, want) {
			t.Errorf("间隔 %q 应产出 %q:\n%s", tc.raw, want, out)
		}
	}
}

func TestContainerCSSGradientFlowNeedsKeyframe(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Visual.BgGradient = Responsive{Desktop: "linear-gradient(90deg, #111, #999)"}
	p.Visual.BgGradientAnimated = true
	out := containerCSSFor(p)
	if !strings.Contains(out, "background-size: 200% 200%;") ||
		!strings.Contains(out, "animation: sky-bg-flow 8s ease infinite;") {
		t.Errorf("流动声明缺失:\n%s", out)
	}
	if !strings.Contains(out, "@keyframes sky-bg-flow {") {
		t.Errorf("流动关键帧未登记（动画会挂着不动）:\n%s", out)
	}

	p.Visual.BgGradientAnimated = false
	if out := containerCSSFor(p); strings.Contains(out, "sky-bg-flow") {
		t.Errorf("未开流动时不该产出流动动画或关键帧:\n%s", out)
	}
}

func TestContainerCSSBackgroundSourceExclusive(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Visual.Pattern = Responsive{Desktop: "dots"}
	p.Visual.BgImage = Responsive{Desktop: "https://cdn.example.com/a.png"}
	p.Visual.BgGradient = Responsive{Desktop: "linear-gradient(90deg, #111, #999)"}
	out := containerCSSFor(p)
	if n := strings.Count(out, "background-image:"); n != 1 {
		t.Errorf("background-image 只能有一条，got %d:\n%s", n, out)
	}
	if !strings.Contains(out, "background-image: linear-gradient(90deg, #111, #999);") {
		t.Errorf("渐变优先级最高:\n%s", out)
	}
	if strings.Contains(out, "url(") || strings.Contains(out, "radial-gradient") {
		t.Errorf("渐变生效时不该再产出背景图或图案:\n%s", out)
	}

	p = &Props{Tag: "div"}
	p.Visual.BgImage = Responsive{Desktop: "https://cdn.example.com/a.png"}
	p.Visual.BgPosition = "custom"
	p.Visual.BgSize = "custom"
	out = containerCSSFor(p)
	for _, notWant := range []string{
		"background-position", "background-size", "background-attachment", "background-repeat",
	} {
		if strings.Contains(out, notWant) {
			t.Errorf("自定义值缺失时不该产出 %s:\n%s", notWant, out)
		}
	}
}

func TestContainerCSSBorderRadiusShadowFallbacks(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Advanced.Border.Style = "dashed"
	if out := containerCSSFor(p); !strings.Contains(out, "border: var(--sky-border-width, 1px) dashed currentColor;") {
		t.Errorf("边框缺项未兜底:\n%s", out)
	}

	p = &Props{Tag: "div"}
	p.Advanced.Radius.Desktop = core.RadiusProps{TopLeft: "2px", TopRight: "8px", BottomRight: "8px", BottomLeft: "8px"}
	out := containerCSSFor(p)
	if !strings.Contains(out, "border-radius: 2px 8px 8px 8px;") {
		t.Errorf("公共圆角缺失:\n%s", out)
	}
	if n := strings.Count(out, "border-radius:"); n != 1 {
		t.Errorf("公共圆角只能出一条 border-radius，got %d:\n%s", n, out)
	}

	p = &Props{Tag: "div"}
	p.Advanced.Shadow = "custom"
	out = containerCSSFor(p)
	if !strings.Contains(out, "box-shadow: 0 4px 12px 0 rgba(0,0,0,.12);") {
		t.Errorf("自定义阴影四参兜底失效:\n%s", out)
	}
	if n := strings.Count(out, "box-shadow:"); n != 1 {
		t.Errorf("自定义与预设级别只能出一条 box-shadow，got %d:\n%s", n, out)
	}

	p = &Props{Tag: "div"}
	p.Advanced.Shadow = "huge"
	if out := containerCSSFor(p); strings.Contains(out, "box-shadow") {
		t.Errorf("未知阴影级别既不兜底也不该产出声明:\n%s", out)
	}
}

func TestContainerCSSScopePrefixOnce(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Drawer.Enabled = true
	p.Drawer.Side = "left"
	p.StyleEx.Overlay = "rgba(0,0,0,.4)"
	p.StyleEx.ShapeDivider = "wave"
	out := containerCSSFor(p)
	if strings.Contains(out, ".sky-c-t .sky-c-t") || strings.Contains(out, ".sky-c-t.sky-c-t") {
		t.Errorf("作用域前缀被拼了两次:\n%s", out)
	}
	for _, want := range []string{
		".sky-container-dialog[data-drawer-overlay]::backdrop {",
		".sky-c-t::before {",
		":where(.sky-c-t) > :where(:not(.sky-bg-layer)) {",
		".sky-c-t .sky-shape svg {",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %q:\n%s", want, out)
		}
	}
}

func TestContainerCSSShapeDividerPosition(t *testing.T) {
	p := &Props{Tag: "div"}
	p.StyleEx.ShapeDivider = "wave"
	out := containerCSSFor(p)
	if !strings.Contains(out, ".sky-c-t .sky-shape-bottom {\n  bottom: 0;\n}") {
		t.Errorf("默认位置应为 bottom:\n%s", out)
	}
	if !strings.Contains(out, "color: currentColor;") {
		t.Errorf("无背景色时形状色应回退 currentColor:\n%s", out)
	}

	p.StyleEx.ShapeDividerPosition = "top"
	p.Advanced.BackgroundColor.Desktop = "#123456"
	out = containerCSSFor(p)
	if !strings.Contains(out, ".sky-c-t .sky-shape-top {\n  top: 0;\n}") {
		t.Errorf("位置应同时进选择器与属性名:\n%s", out)
	}
	if !strings.Contains(out, "color: #123456;") {
		t.Errorf("形状色应跟随容器背景色:\n%s", out)
	}
	if strings.Contains(out, "sky-shape-bottom") {
		t.Errorf("位置为 top 时不该再有 bottom 形态:\n%s", out)
	}
}

func TestContainerCSSInteractionSitsBetweenMainAndPosition(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Layout.Engine = EngineFlex
	p.Layout.Flex = &FlexProps{}
	p.Advanced.Interaction.HoverEffect = "lift"
	p.Drawer.Enabled = true
	p.Drawer.Side = "left"
	p.StyleEx.Order = 2

	var b core.CSSBuckets
	compileCSS("t", p, &b)
	core.CompileAdvanced("t", &p.Advanced, &b)
	layered := b.LayeredCSS()

	baseAt := strings.Index(layered, "@layer sky-base {")
	localAt := strings.Index(layered, "@layer sky-local {")
	if baseAt < 0 || localAt < 0 || localAt <= baseAt {
		t.Fatalf("分层缺失或顺序错位（base=%d local=%d）:\n%s", baseAt, localAt, layered)
	}
	basePart := layered[baseAt:localAt]
	main := strings.Index(basePart, ".sky-c-t {\n  display: flex;\n}")
	pos := strings.Index(basePart, ".sky-container-dialog")
	order := strings.Index(basePart, "order: 2;")
	if main < 0 || pos < 0 || order < 0 {
		t.Fatalf("base 层段落缺失（main=%d pos=%d order=%d）:\n%s", main, pos, order, basePart)
	}
	if !(main < pos && pos < order) {
		t.Errorf("base 层段落顺序错位（main=%d pos=%d order=%d）:\n%s", main, pos, order, basePart)
	}
	if !strings.Contains(layered[localAt:], "transition: transform var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out), box-shadow var(--sky-tr-duration, 200ms) var(--sky-easing, ease-out);") {
		t.Errorf("交互规则应落入更高优先级的 @layer sky-local:\n%s", layered[localAt:])
	}
}

func TestContainerCSSGridBreakpoints(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Layout.Engine = EngineGrid
	p.Layout.Grid = &GridProps{Columns: ResponsiveInt{Desktop: 3, Mobile: 1}, ColumnGap: Responsive{Desktop: "20px"}}
	out := containerCSSFor(p)
	if !strings.Contains(out, "grid-template-columns: repeat(3, minmax(0, 1fr));") {
		t.Errorf("桌面列数缺失:\n%s", out)
	}
	if !strings.Contains(out, "@media (max-width: 767px) {\n.sky-c-t {\n  grid-template-columns: repeat(1, minmax(0, 1fr));\n}\n}") {
		t.Errorf("手机列数未进媒体查询:\n%s", out)
	}
	if strings.Contains(out, "max-width: 1024px") {
		t.Errorf("平板端未设列数，不该产出媒体查询:\n%s", out)
	}
}

func TestContainerCSSSwitchesStaySilent(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("t", &Props{Tag: "div"}, &b)
	out := b.String() + b.ContainerQueryCSS() + b.TopLevelCSS()
	for _, notWant := range []string{
		"container-type", "--sky-card-layout", "content-visibility", "safe-area-inset",
		"@media", "::before", ":target", "order:", "sky-shape", "sky-bg-fade",
	} {
		if strings.Contains(out, notWant) {
			t.Errorf("默认关闭的开关不该产出 %q:\n%s", notWant, out)
		}
	}
}

func TestContainerCSSContainerQueryContext(t *testing.T) {
	p := &Props{Tag: "div"}
	p.StyleEx.ContainerQuery = true
	out := containerCSSFor(p)
	if !strings.Contains(out, "container-type: inline-size;\n  container-name: sky-theme;") {
		t.Errorf("容器查询上下文缺 type 或 name:\n%s", out)
	}
}

func TestContainerCSSResponsiveBreakpoints(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Layout.Engine = EngineFlex
	p.Layout.Flex = &FlexProps{
		Direction: Responsive{Desktop: "row", Mobile: "column"},
		Wrap:      Responsive{Desktop: "wrap", Mobile: "nowrap"},
		Gap:       Responsive{Desktop: "16px", Mobile: "8px"},
	}
	p.Advanced.MaxWidth = core.ResponsiveString{Desktop: "1200px", Tablet: "960px"}
	p.Advanced.Width = core.ResponsiveString{Mobile: "100%"}
	p.Advanced.MinHeight = core.ResponsiveString{Desktop: "200px"}
	out := containerCSSFor(p)

	for _, want := range []string{
		"flex-direction: row;",
		"flex-wrap: wrap;",
		"gap: 16px;",
		"max-width: 1200px;",
		"min-height: 200px;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("桌面声明缺失 %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "@media (max-width: 1024px)") || !strings.Contains(out, "max-width: 960px;") {
		t.Errorf("平板 max-width 未进媒体查询:\n%s", out)
	}
	mobile := out[strings.Index(out, "@media (max-width: 767px)"):]
	for _, want := range []string{"flex-direction: column;", "flex-wrap: nowrap;", "gap: 8px;", "width: 100%;"} {
		if !strings.Contains(mobile, want) {
			t.Errorf("手机端声明缺失 %q:\n%s", want, mobile)
		}
	}
	// 未设置的端不产出声明（空值不得写成空规则）。
	if strings.Contains(out, "flex-wrap: ;") || strings.Contains(out, "max-width: ;") {
		t.Errorf("空值不该产出空声明:\n%s", out)
	}
}

func TestContainerCSSZIndexAndShapeColor(t *testing.T) {
	p := &Props{Tag: "div"}
	advanced := core.AdvancedProps{ZIndex: 5}
	p.StyleEx.ShapeDivider = "wave"
	p.StyleEx.ShapeColor = "#abcdef"
	out := containerCSSFor(p)
	var bucket core.CSSBuckets
	core.CompileAdvanced("t", &advanced, &bucket)
	out += bucket.String()
	if !strings.Contains(out, "z-index: 5;") {
		t.Errorf("z-index 未输出:\n%s", out)
	}
	if !strings.Contains(out, "color: #abcdef;") {
		t.Errorf("分隔线颜色应优先于背景色:\n%s", out)
	}

	p2 := &Props{Tag: "div"}
	if out := containerCSSFor(p2); strings.Contains(out, "z-index") {
		t.Errorf("未设置层级时不该产出 z-index:\n%s", out)
	}
}

func TestContainerResponsiveLegacyShapes(t *testing.T) {
	// 旧文档用字符串 / 布尔表达 flex 参数，反序列化时归一到 desktop。
	var p Props
	if err := json.Unmarshal([]byte(`{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","wrap":true,"gap":"12px"}}}`), &p); err != nil {
		t.Fatalf("旧形状反序列化失败: %v", err)
	}
	if p.Layout.Flex.Direction.Desktop != "row" || p.Layout.Flex.Gap.Desktop != "12px" || p.Layout.Flex.Wrap.Desktop != "wrap" {
		t.Errorf("旧形状未归一到 desktop: %+v", p.Layout.Flex)
	}
	if err := validateProps(&p); err != nil {
		t.Errorf("归一后应通过校验: %v", err)
	}
}

func TestContainerResponsiveSlidesLegacyAndInherit(t *testing.T) {
	var p Props
	if err := json.Unmarshal([]byte(`{"tag":"div","visual":{"bgSlides":["a.png","b.png"]}}`), &p); err != nil {
		t.Fatalf("旧数组反序列化失败: %v", err)
	}
	if len(p.Visual.BgSlides.Desktop) != 2 || len(p.Visual.BgSlides.Tablet) != 0 {
		t.Fatalf("旧数组应归一到 desktop: %+v", p.Visual.BgSlides)
	}
	if got := respSlidesPick(p.Visual.BgSlides, "mobile"); len(got) != 2 {
		t.Errorf("手机端应继承桌面图集，got %v", got)
	}
}

func TestContainerBgTypeInheritance(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Visual.BgType = Responsive{Desktop: "image", Tablet: "slides"}
	p.Visual.BgImage = Responsive{Desktop: "a.png"}
	p.Visual.BgSlides = ResponsiveSlides{Desktop: []string{"s1.png"}}
	if got := bgTypeEffective(p, "desktop"); got != "image" {
		t.Errorf("桌面类型应为 image，got %q", got)
	}
	if got := bgTypeEffective(p, "tablet"); got != "slides" {
		t.Errorf("平板类型应为 slides，got %q", got)
	}
	if got := bgTypeEffective(p, "mobile"); got != "image" {
		t.Errorf("手机应继承桌面 image，got %q", got)
	}

	// 只有一端显式设置了类型与素材时，三端都用它。
	p2 := &Props{Tag: "div"}
	p2.Visual.BgType = Responsive{Tablet: "video"}
	p2.Visual.BgVideo = Responsive{Tablet: "https://cdn.example.com/v.mp4"}
	for _, d := range []string{"desktop", "tablet", "mobile"} {
		if got := bgTypeEffective(p2, d); got != "video" {
			t.Errorf("%s 端应使用唯一一套 video，got %q", d, got)
		}
	}
}

func TestContainerBgLayersPerDevice(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Visual.BgType = Responsive{Desktop: "image", Tablet: "slides", Mobile: "none"}
	p.Visual.BgImage = Responsive{Desktop: "a.png"}
	p.Visual.BgSlides = ResponsiveSlides{Desktop: []string{"s1.png", "s2.png"}}
	v := BuildView(p)
	kinds := map[string]string{}
	for _, layer := range v.BgLayers {
		kinds[layer.Device] = layer.Kind
	}
	if kinds["desktop"] != "image" || kinds["tablet"] != "slides" || kinds["mobile"] != "" {
		t.Errorf("图层分配错误: %+v", kinds)
	}
	if !v.NeedsBgInit || !strings.Contains(v.Attrs, "data-bg-layers") {
		t.Errorf("轮播图层应触发增强脚本: attrs=%q", v.Attrs)
	}
	out := containerCSSFor(p)
	if !strings.Contains(out, "@keyframes sky-bg-fade-t-2 {") {
		t.Errorf("平板轮播应生成自己的关键帧:\n%s", out)
	}
	if strings.Contains(out, "sky-bg-fade-d-") {
		t.Errorf("桌面是图片，不该生成桌面轮播关键帧:\n%s", out)
	}
}

func TestContainerBgVideoLayer(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Visual.BgType = Responsive{Desktop: "video"}
	p.Visual.BgVideo = Responsive{Desktop: "https://cdn.example.com/v.mp4"}
	p.Visual.BgVideoPoster = Responsive{Desktop: "https://cdn.example.com/p.jpg"}
	v := BuildView(p)
	if len(v.BgLayers) != 1 || v.BgLayers[0].Kind != "video" || v.BgLayers[0].Video == "" || v.BgLayers[0].Poster == "" {
		t.Fatalf("视频图层缺失: %+v", v.BgLayers)
	}
	if !v.NeedsBgInit {
		t.Errorf("视频图层应触发增强脚本")
	}
	out := containerCSSFor(p)
	if !strings.Contains(out, "display: block;") {
		t.Errorf("视频图层显示规则缺失:\n%s", out)
	}
	// 手机没设类型，继承桌面视频：桌面层在手机端继续显示。
	if !strings.Contains(out, "display: block;") || !strings.Contains(out, "display: none;") {
		t.Errorf("图层显隐规则缺失:\n%s", out)
	}
}

func TestContainerTagControlMatchesAllowedTags(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("解析控件失败: %v", err)
	}
	var options []string
	for _, c := range controls {
		if c.Key != "tag" {
			continue
		}
		for _, o := range c.Options {
			options = append(options, o.Value)
		}
	}
	if len(options) == 0 {
		t.Fatal("语义标签下拉未登记选项")
	}
	got := map[string]bool{}
	for _, v := range options {
		got[v] = true
	}
	for tag := range allowedContainerTags {
		if !got[tag] {
			t.Errorf("语义标签下拉缺少 %q", tag)
		}
	}
	if len(got) != len(allowedContainerTags) {
		t.Errorf("选项数量 %d 与白名单 %d 不一致", len(got), len(allowedContainerTags))
	}
}

// 所有容器尺寸和间距只通过公共高级属性暴露。
func TestContainerGeometryHasSingleAuthority(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, c := range controls {
		keys[c.Key] = true
		if strings.HasPrefix(c.Key, "box.") && c.Key != "box.overflow" {
			t.Fatalf("容器重复几何入口: %s", c.Key)
		}
	}
	for _, key := range []string{"advanced.width", "advanced.height", "advanced.minHeight", "advanced.maxWidth", "advanced.margin", "advanced.padding"} {
		if !keys[key] {
			t.Errorf("公共几何入口缺失 %s", key)
		}
	}
}

// 只在一端设版心时，「水平居中」同样要生效：判断不能只看桌面值。
func TestContainerCenterAppliesWhenOnlyMobileMaxWidth(t *testing.T) {
	p := &Props{Tag: "div"}
	p.Advanced.MaxWidth = core.ResponsiveString{Mobile: "640px"}
	p.Advanced.Margin = core.ResponsiveSpacing{Desktop: core.Spacing{Left: "auto", Right: "auto"}}
	out := containerCSSFor(p)
	if !strings.Contains(out, "margin-left: auto;") && !strings.Contains(out, "margin: 0 auto 0 auto") {
		t.Errorf("手机端设了版心也应输出居中:\n%s", out)
	}
}

func TestContainerHideOnScrollAttribute(t *testing.T) {
	plain := BuildView(&Props{Tag: "div"})
	if strings.Contains(plain.Attrs, "data-header-hide-scroll") {
		t.Fatalf("默认不应输出 data-header-hide-scroll: %s", plain.Attrs)
	}
	topBar := BuildView(&Props{Tag: "div", HideOnScroll: true})
	if !strings.Contains(topBar.Attrs, `data-header-hide-scroll="1"`) {
		t.Fatalf("开启 HideOnScroll 应输出 data-header-hide-scroll=1: %s", topBar.Attrs)
	}
}

func TestContainerStickyDefaultZIndex(t *testing.T) {
	out := containerCSSFor(&Props{
		Tag:      "header",
		Advanced: core.AdvancedProps{Interaction: core.InteractionProps{Sticky: true}},
	})
	if !strings.Contains(out, "position: sticky;") || !strings.Contains(out, "z-index: var(--sky-z-sticky, 30);") {
		t.Fatalf("吸顶容器未自动补齐默认 z-index: var(--sky-z-sticky, 30):\n%s", out)
	}

	custom := containerCSSFor(&Props{
		Tag:      "header",
		Advanced: core.AdvancedProps{ZIndex: 45, Interaction: core.InteractionProps{Sticky: true}},
	})
	if strings.Contains(custom, "z-index: var(--sky-z-sticky, 30);") {
		t.Fatalf("用户已显式填 ZIndex 时不应再输出默认吸顶 z-index:\n%s", custom)
	}
}

func TestContainerOverflowClip(t *testing.T) {
	p := &Props{
		Tag: "section",
		Layout: LayoutProps{
			Engine: EngineFlex,
			Flex:   &FlexProps{},
		},
		Box: BoxProps{Overflow: "clip"},
	}
	if err := validateProps(p); err != nil {
		t.Fatalf("overflow=clip 校验应通过: %v", err)
	}
	out := containerCSSFor(p)
	if !strings.Contains(out, "overflow: clip;") {
		t.Fatalf("编译产物应包含 overflow: clip;:\n%s", out)
	}

	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	var foundClip bool
	for _, c := range controls {
		if c.Key != "box.overflow" {
			continue
		}
		for _, opt := range c.Options {
			if opt.Value == "clip" && opt.Label == "裁剪(保留吸顶)" {
				foundClip = true
				break
			}
		}
	}
	if !foundClip {
		t.Fatalf("box.overflow 控件应包含 clip=裁剪(保留吸顶) 选项")
	}
}

func TestContainerCursorText(t *testing.T) {
	v := BuildView(&Props{
		Tag:      "div",
		Advanced: core.AdvancedProps{Interaction: core.InteractionProps{CursorText: "Play"}},
	})
	if !strings.Contains(v.Attrs, `data-cursor-text="Play"`) {
		t.Fatalf("Attrs 应包含 data-cursor-text，实际: %s", v.Attrs)
	}
	var hasFeat bool
	for _, a := range v.FeatureAttrs {
		if a == "data-cursor-text" {
			hasFeat = true
		}
	}
	if !hasFeat {
		t.Fatalf("FeatureAttrs 应包含 data-cursor-text，实际: %v", v.FeatureAttrs)
	}
	if err := core.ValidateInteraction(core.InteractionProps{CursorText: "<script>"}); err == nil {
		t.Fatal("含尖括号的 CursorText 应校验失败")
	}
}

func TestContainerGridTracksPriorityAndValidation(t *testing.T) {
	p := &Props{
		Tag: "div",
		Layout: LayoutProps{
			Engine: EngineGrid,
			Grid: &GridProps{
				Columns: ResponsiveInt{Desktop: 4, Tablet: 2, Mobile: 1},
				Preset:  Responsive{Desktop: "2-1"},
				Tracks: Responsive{
					Desktop: "minmax(0, 1.3fr) minmax(0, 0.7fr) minmax(0, 1fr) minmax(0, 1fr)",
					Tablet:  "minmax(0, 1.25fr) minmax(0, 0.75fr)",
				},
			},
		},
	}
	if err := validateProps(p); err != nil {
		t.Fatalf("合法 Grid.Tracks 校验应通过: %v", err)
	}
	out := containerCSSFor(p)
	if !strings.Contains(out, "grid-template-columns: minmax(0, 1.3fr) minmax(0, 0.7fr) minmax(0, 1fr) minmax(0, 1fr);") {
		t.Errorf("桌面端 Tracks 应优先于 Preset 与 Columns:\n%s", out)
	}
	if !strings.Contains(out, "@media (max-width: 1024px) {\n.sky-c-t {\n  grid-template-columns: minmax(0, 1.25fr) minmax(0, 0.75fr);") {
		t.Errorf("平板端 Tracks 应写入 1024px 媒体查询:\n%s", out)
	}
	if !strings.Contains(out, "@media (max-width: 767px) {\n.sky-c-t {\n  grid-template-columns: repeat(1, minmax(0, 1fr));") {
		t.Errorf("手机端未设 Tracks 时应自动兜底单列:\n%s", out)
	}

	// Tracks 已在桌面设置时，Columns.Desktop=0 也应允许通过校验。
	tracksOnly := &Props{
		Tag: "div",
		Layout: LayoutProps{
			Engine: EngineGrid,
			Grid: &GridProps{
				Tracks: Responsive{Desktop: "minmax(0, 1.2fr) minmax(0, 0.8fr)"},
			},
		},
	}
	if err := validateProps(tracksOnly); err != nil {
		t.Fatalf("仅设置 Desktop Tracks 时应允许 Columns 为 0: %v", err)
	}

	// 非法轨道字符串应被拒绝。
	for _, bad := range []string{
		"1fr; color: red",
		"url(https://evil.test)",
		"minmax(0, 0fr) 1fr",
		"1fr 2fr 3fr 4fr 5fr 6fr 7fr 8fr 9fr 10fr 11fr 12fr 13fr",
	} {
		invalid := &Props{
			Tag: "div",
			Layout: LayoutProps{
				Engine: EngineGrid,
				Grid: &GridProps{
					Columns: ResponsiveInt{Desktop: 2},
					Tracks:  Responsive{Desktop: bad},
				},
			},
		}
		if err := validateProps(invalid); err == nil {
			t.Errorf("非法栅格轨道 %q 应校验失败", bad)
		}
	}
}
