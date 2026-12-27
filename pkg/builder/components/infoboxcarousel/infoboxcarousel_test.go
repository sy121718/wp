package infoboxcarousel_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/components/infoboxcarousel"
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
	doc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ifc","type":"core.infoboxcarousel","props":` + props + `}]}`
	page, err := builder.ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	// 增强脚本的注入依赖基础源（站点公共 enhance.js）；不提供时构建期直接跳过，
	// 轮播在产物里就是死结构 —— 必须给，才能验证脚本真的接上了。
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

const threeCards = `{"items":[
	{"visualType":"number","iconText":"01.","title":"第一张","subtitle":"副标题","content":"第一行\n第二行","buttonText":"了解更多","link":"/about"},
	{"visualType":"icon","image":"https://example.com/icon.png","title":"第二张"},
	{"visualType":"background","image":"https://example.com/bg.png","overlay":50,"title":"第三张","link":"https://example.com/x","linkTarget":"_blank"}
],"showArrows":true,"showDots":true}`

// TestRendersSliderContract 守「复用 slider 增强脚本」的前提：
// DOM 结构与 core.slider 一致，脚本才找得到元素。
func TestRendersSliderContract(t *testing.T) {
	out := compileDoc(t, threeCards).HTML

	for _, want := range []string{
		`data-slider="ifc"`,
		`data-track="1"`,
		`class="sky-slider-track"`,
		`class="sky-slide"`,
		`id="sky-slide-ifc-0"`,
		`data-prev="1"`,
		`data-next="1"`,
		`class="sky-slider-dot"`,
		`href="#sky-slide-ifc-2"`,
		`tabindex="0"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("产物缺少 %q —— 脚本按这些特征找元素，缺一个轮播就不动：\n%s", want, out)
		}
	}
	if got := strings.Count(out, `class="sky-slide"`); got != 3 {
		t.Fatalf("应有 3 屏，实际 %d 屏", got)
	}
	if got := strings.Count(out, `class="sky-slider-dot"`); got != 3 {
		t.Fatalf("应有 3 个圆点，实际 %d 个", got)
	}
}

// TestEmptyFieldsOmitted 逐个字段钉住「空值整条不产出」。
// 每条用例只留一个字段为空，其余字段都有值，避免「整张卡都空」掩盖单字段的分支错误。
func TestEmptyFieldsOmitted(t *testing.T) {
	base := map[string]string{
		"visualType": `"number"`,
		"iconText":   `"01."`,
		"title":      `"标题"`,
		"subtitle":   `"副标题"`,
		"content":    `"描述"`,
		"buttonText": `"按钮"`,
		"link":       `"/about"`,
	}
	// cardProps 用 base 拼一张卡的 props JSON；drop 里的键整条省略。
	cardProps := func(drop ...string) string {
		var parts []string
		for _, k := range []string{"visualType", "iconText", "image", "overlay", "title", "subtitle", "content", "buttonText", "link", "linkTarget"} {
			if slices.Contains(drop, k) {
				continue
			}
			v, ok := base[k]
			if !ok {
				continue
			}
			parts = append(parts, "\""+k+"\":"+v)
		}
		return `{"items":[{` + strings.Join(parts, ",") + `}]}`
	}

	cases := []struct {
		name  string
		props string
		not   []string
	}{
		{"iconText 空", cardProps("iconText"), []string{"sky-ifc-number"}},
		{"title 空", cardProps("title"), []string{"sky-ifc-title"}},
		{"subtitle 空", cardProps("subtitle"), []string{"sky-ifc-subtitle"}},
		{"content 空", cardProps("content"), []string{"sky-ifc-text"}},
		{"buttonText 空", cardProps("buttonText"), []string{"sky-ifc-btn"}},
		{"link 空", cardProps("link"), []string{`<a class="sky-ifc-card`}},
		{"visualType=none", `{"items":[{"visualType":"none","image":"https://example.com/i.png","iconText":"01.","title":"标题"}]}`, []string{"sky-ifc-icon", "sky-ifc-number", "is-bg"}},
		{"icon 模式无图", `{"items":[{"visualType":"icon","title":"标题"}]}`, []string{"<img", "sky-ifc-icon"}},
		{"background 模式无图", `{"items":[{"visualType":"background","title":"标题"}]}`, []string{"is-bg", "--sky-ifc-bg"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := compileDoc(t, c.props).HTML
			for _, not := range c.not {
				if strings.Contains(out, not) {
					t.Fatalf("应整条不产出 %q：\n%s", not, out)
				}
			}
		})
	}
}

// TestVisualTypeBranches 守四档各自的产物形状：编号 / 图标 / 背景图 / 无。
func TestVisualTypeBranches(t *testing.T) {
	number := compileDoc(t, `{"items":[{"visualType":"number","iconText":"01.","title":"标题"}]}`).HTML
	if !strings.Contains(number, `<span class="sky-ifc-number">01.</span>`) {
		t.Errorf("number 模式应输出编号文字：\n%s", number)
	}
	if strings.Contains(number, "<img") {
		t.Errorf("number 模式不应输出图片：\n%s", number)
	}

	icon := compileDoc(t, `{"items":[{"visualType":"icon","image":"https://example.com/i.png","title":"标题"}]}`).HTML
	if !strings.Contains(icon, `<span class="sky-ifc-icon"><img src="https://example.com/i.png" alt="标题"`) {
		t.Errorf("icon 模式应输出图标，alt 用标题兜底：\n%s", icon)
	}
	if strings.Contains(icon, "sky-ifc-number") {
		t.Errorf("icon 模式不应输出编号：\n%s", icon)
	}

	bg := compileDoc(t, `{"items":[{"visualType":"background","image":"https://example.com/bg.png","overlay":50,"title":"标题"}]}`).HTML
	for _, want := range []string{
		`class="sky-ifc-card is-bg"`,
		`style="--sky-ifc-bg:url('https://example.com/bg.png');--sky-ifc-overlay:0.50"`,
	} {
		if !strings.Contains(bg, want) {
			t.Errorf("background 模式缺少 %q：\n%s", want, bg)
		}
	}

	none := compileDoc(t, `{"items":[{"visualType":"none","title":"标题"}]}`).HTML
	if strings.Contains(none, "sky-ifc-icon") || strings.Contains(none, "sky-ifc-number") || strings.Contains(none, "is-bg") {
		t.Errorf("none 模式不应输出任何图标区：\n%s", none)
	}
	if !strings.Contains(none, ">标题</h3>") {
		t.Errorf("none 模式仍应输出标题：\n%s", none)
	}

	// 未声明 visualType 时默认编号文字。
	def := compileDoc(t, `{"items":[{"iconText":"02.","title":"标题"}]}`).HTML
	if !strings.Contains(def, "sky-ifc-number") {
		t.Errorf("visualType 缺省应为编号文字：\n%s", def)
	}

	// 遮罩默认 35：background 模式没填 overlay 时不能退化成无遮罩。
	noOverlay := compileDoc(t, `{"items":[{"visualType":"background","image":"https://example.com/bg.png"}]}`).HTML
	if !strings.Contains(noOverlay, "--sky-ifc-overlay:0.35") {
		t.Errorf("未填遮罩时应使用默认 35%%：\n%s", noOverlay)
	}
}

// TestCardBecomesLinkWithoutButton 守「按钮为空但挂了链接时整卡可点」：
// 此时卡片本身是 a；有按钮文字时按钮承接链接，卡片不能再包 a（嵌套 a 会被浏览器拆开）。
func TestCardBecomesLinkWithoutButton(t *testing.T) {
	noButton := compileDoc(t, `{"items":[{"title":"标题","link":"/about"}]}`).HTML
	if !strings.Contains(noButton, `<a class="sky-ifc-card" href="/about">`) {
		t.Fatalf("没有按钮时应把整张卡片包成链接：\n%s", noButton)
	}
	if strings.Contains(noButton, "sky-ifc-btn") {
		t.Errorf("没有按钮文字时不应输出按钮：\n%s", noButton)
	}

	withButton := compileDoc(t, `{"items":[{"title":"标题","buttonText":"按钮","link":"/about"}]}`).HTML
	if strings.Contains(withButton, `<a class="sky-ifc-card`) {
		t.Errorf("有按钮时卡片不应再是 a：\n%s", withButton)
	}
	if !strings.Contains(withButton, `<a class="sky-ifc-btn btn btn-primary" href="/about">按钮</a>`) {
		t.Errorf("有按钮文字时应由按钮承接链接：\n%s", withButton)
	}

	// 按钮有文字但没有链接：按钮退化成 span，仍可见但不可点。
	btnNoLink := compileDoc(t, `{"items":[{"title":"标题","buttonText":"按钮"}]}`).HTML
	if !strings.Contains(btnNoLink, `<span class="sky-ifc-btn">按钮</span>`) {
		t.Errorf("没有链接时按钮应为 span：\n%s", btnNoLink)
	}
	if strings.Contains(btnNoLink, "<a class=\"sky-ifc") {
		t.Errorf("没有链接时不应出现任何 a：\n%s", btnNoLink)
	}
}

// TestLinkTargetOutput 守打开方式：_blank 带 target 与 rel，_self 不输出 target。
func TestLinkTargetOutput(t *testing.T) {
	blank := compileDoc(t, `{"items":[{"title":"标题","buttonText":"按钮","link":"https://example.com","linkTarget":"_blank"}]}`).HTML
	if !strings.Contains(blank, `href="https://example.com" target="_blank" rel="noopener"`) {
		t.Fatalf("_blank 应带 target 与 rel=noopener：\n%s", blank)
	}

	self := compileDoc(t, `{"items":[{"title":"标题","buttonText":"按钮","link":"https://example.com","linkTarget":"_self"}]}`).HTML
	if strings.Contains(self, `target="_blank"`) {
		t.Fatalf("_self 不应输出 target：\n%s", self)
	}
}

// TestFirstCardImagePriority 守首屏图片的加载优先级：
// 第一张卡是 LCP 候选，其余必须惰性加载。
func TestFirstCardImagePriority(t *testing.T) {
	out := compileDoc(t, `{"items":[
		{"visualType":"icon","image":"https://example.com/1.png","title":"一"},
		{"visualType":"icon","image":"https://example.com/2.png","title":"二"}
	]}`).HTML

	splitAt := strings.Index(out, `id="sky-slide-ifc-1"`)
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
	if !strings.Contains(rest, `loading="lazy"`) {
		t.Errorf("第二张应惰性加载：\n%s", rest)
	}
}

// TestContentPlainTextWithNewline 守描述是纯文本：HTML 被转义，换行保留给
// CSS 的 white-space: pre-line 呈现。
func TestContentPlainTextWithNewline(t *testing.T) {
	out := compileDoc(t, `{"items":[{"title":"标题","content":"第一行\n<b>第二行</b>"}]}`).HTML
	if strings.Contains(out, "<b>") {
		t.Fatalf("描述里的标签必须被转义：\n%s", out)
	}
	if !strings.Contains(out, "&lt;b&gt;") {
		t.Fatalf("描述应输出转义后的尖括号：\n%s", out)
	}
	if !strings.Contains(out, "第一行\n&lt;b&gt;") {
		t.Fatalf("描述应保留换行：\n%s", out)
	}
}

// cssDecls 摘出某条属性的全部声明（精确到「属性:」前缀，避免 border 命中 border-radius）。
func cssDecls(css, prop string) []string {
	var out []string
	for _, line := range strings.Split(css, "\n") {
		d := strings.TrimSpace(line)
		if strings.HasPrefix(d, prop+":") {
			out = append(out, d)
		}
	}
	return out
}

func sorted(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

// TestPerViewAndGap 守每屏张数与间距进了 CSS 而不是输出成脚本不认识的 data-*：
// flex-basis 精确到百分比，间距由每屏左右内边距承担，滚动视口不外扩。
func TestPerViewAndGap(t *testing.T) {
	three := compileDoc(t, `{"items":[{"title":"A"}],"perView":3,"gap":24}`).CSS
	got := sorted(slideFlexDecls(three))
	want := sorted([]string{
		"flex: 0 0 33.3333%;",
		"flex: 0 0 50.0000%;",
		"flex: 0 0 100.0000%;",
	})
	if !slices.Equal(got, want) {
		t.Fatalf("每屏 3 张的三端 flex 声明不对:\n got=%v\nwant=%v", got, want)
	}
	if gaps := componentDecls(three, "margin"); !slices.Contains(gaps, "margin: 0;") {
		t.Errorf("滚动视口应保留零外边距，实际 %v", gaps)
	}
	if paddings := componentDecls(three, "padding"); !slices.Contains(paddings, "padding: 0 calc(24px / 2);") {
		t.Errorf("间距应进每屏左右内边距，实际 %v", paddings)
	}

	// perView=1 时三端都应是整宽（平板收窄规则不能把单张卡切成两屏）。
	one := sorted(slideFlexDecls(compileDoc(t, `{"items":[{"title":"A"}],"perView":1,"gap":0}`).CSS))
	wantOne := sorted([]string{
		"flex: 0 0 100.0000%;",
		"flex: 0 0 100.0000%;",
		"flex: 0 0 100.0000%;",
	})
	if !slices.Equal(one, wantOne) {
		t.Fatalf("每屏 1 张时应三端整宽:\n got=%v\nwant=%v", one, wantOne)
	}

	// 未设置 perView 时默认 3；未设置 gap 时默认 0。
	def := sorted(slideFlexDecls(compileDoc(t, `{"items":[{"title":"A"}]}`).CSS))
	if !slices.Equal(def, want) {
		t.Fatalf("perView 缺省应为 3:\n got=%v\nwant=%v", def, want)
	}
	// DefaultProps 的卡片间距是 24px：不填 gap 时用的是默认值，不是 0。
	if gaps := componentDecls(compileDoc(t, `{"items":[{"title":"A"}]}`).CSS, "margin"); !slices.Contains(gaps, "margin: 0;") {
		t.Errorf("gap 缺省应取 DefaultProps 的 24px，实际 %v", gaps)
	}
}

// TestCSSUsesTokensOnly 守「色值一律令牌 + 兜底、零 !important」。
//
// 用声明切片而不是 strings.Contains：后者会被 border-collapse 之类的近似串骗过，
// 也无法发现「某条 background 没走令牌」。
func TestCSSUsesTokensOnly(t *testing.T) {
	// 只看本组件的规则块：产物 CSS 里还含构建期统一注入的 prefers-reduced-motion
	// 片段，它自带 !important，不属于本组件，也不能掩盖/冒充本组件的声明。
	bodies := componentBodies(stripCSSComments(compileDoc(t, threeCards).CSS))
	if len(bodies) == 0 {
		t.Fatal("产物里找不到 .sky-c-ifc 规则块")
	}

	for _, body := range bodies {
		if strings.Contains(body, "!important") || strings.Contains(body, "! important") {
			t.Fatalf("组件 CSS 不允许 !important，命中块：%s", body)
		}
		// 承载颜色的属性必须走令牌。border 的简写不在此列：它的宽度/线型不是色值，
		// 里面真出现裸色值由下面的 hex 扫描兜住。
		ensureToken := func(d string) {
			idx := strings.Index(d, ":")
			value := strings.TrimSpace(d[idx+1:])
			if !strings.Contains(value, "var(--") {
				t.Errorf("声明 %q 没有使用主题令牌", d)
			}
		}
		for _, prop := range []string{"background", "background-color", "border-color", "box-shadow"} {
			for _, d := range cssDecls(body, prop) {
				ensureToken(d)
			}
		}
		// color 允许 inherit：背景图模式靠继承把文字反转成浅色，写死令牌反而更脆。
		for _, d := range cssDecls(body, "color") {
			if strings.Contains(d, "inherit") || strings.Contains(d, "currentcolor") {
				continue
			}
			ensureToken(d)
		}

		// 裸色值：每个 #hex 都必须处在 var(--token, <fallback>) 的兜底位置。
		hexRe := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`)
		for _, m := range hexRe.FindAllStringIndex(body, -1) {
			if !inVarFallback(body, m[0]) {
				t.Errorf("裸色值 %q（应写成 var(--sky-c-*, 兜底)）", body[m[0]:m[1]])
			}
		}
	}
}

// componentBodies 摘出选择器含本组件类名的规则体：按 } 切块，每块的最后一个 {
// 之前是选择器、之后是声明体。@media 包装块因此被拆开，但内层选择器仍带前缀。
func componentBodies(css string) []string {
	const sel = ".sky-c-ifc"
	var out []string
	for _, chunk := range strings.Split(css, "}") {
		brace := strings.LastIndex(chunk, "{")
		if brace < 0 {
			continue
		}
		if !strings.Contains(chunk[:brace], sel) {
			continue
		}
		out = append(out, chunk[brace+1:])
	}
	return out
}

// slideFlexDecls 只取每屏的 flex-basis 声明（`flex: 0 0 <百分比>`）。
// 卡片自己也用 flex 撑满行高，那条 `flex: 1 1 auto` 不属于「每屏张数」的判据。
func slideFlexDecls(css string) []string {
	var out []string
	for _, d := range componentDecls(css, "flex") {
		if strings.HasPrefix(d, "flex: 0 0 ") {
			out = append(out, d)
		}
	}
	return out
}

// componentDecls 只在本组件的规则体里找声明，避开构建期注入的全局片段。
func componentDecls(css, prop string) []string {
	var out []string
	for _, body := range componentBodies(css) {
		out = append(out, cssDecls(body, prop)...)
	}
	return out
}

// stripCSSComments 去掉注释块：注释里的说明文字不是声明，断言只看真正生效的规则。
func stripCSSComments(css string) string {
	var out strings.Builder
	for {
		start := strings.Index(css, "/*")
		if start < 0 {
			out.WriteString(css)
			return out.String()
		}
		out.WriteString(css[:start])
		end := strings.Index(css[start:], "*/")
		if end < 0 {
			return out.String()
		}
		css = css[start+end+2:]
	}
}

// inVarFallback 判断这个色值是否处在 var(--token, <fallback>) 的兜底位置。
// 与 scripts/check-component-colors.sh 同一判据：向前找最近的未闭合 var(。
func inVarFallback(src string, pos int) bool {
	depth := 0
	for i := pos - 1; i >= 0; i-- {
		switch src[i] {
		case ')':
			depth++
		case '(':
			if depth == 0 {
				j := i - 1
				for j >= 0 && (src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z' || src[j] >= '0' && src[j] <= '9' || src[j] == '-' || src[j] == '_') {
					j--
				}
				if src[j+1:i] != "var" {
					return false
				}
				rest := src[i+1 : pos]
				first := strings.TrimSpace(strings.SplitN(rest, ",", 2)[0])
				return strings.HasPrefix(first, "--")
			}
			depth--
		}
	}
	return false
}

// TestEnhanceScriptInjectedOnce 守「不复制第二份轮播脚本」。
// 组件不注册 EnhanceBlock，靠 data-slider 命中 slider 包登记的 block；
// 一旦有人在本包补一个同名或同源的注册，页面里就会出现两份实现。
func TestEnhanceScriptInjectedOnce(t *testing.T) {
	cp := compileDoc(t, threeCards)
	out, err := builder.RenderDocument(cp)
	if err != nil {
		t.Fatalf("RenderDocument: %v", err)
	}
	if !strings.Contains(out, `runSiteEnhancements([[initSliders,"[data-slider]"]])`) {
		t.Fatalf("增强脚本没有初始化 initSliders —— 轮播在产物里是死结构")
	}
	if got := strings.Count(out, "function initSliders"); got != 1 {
		t.Fatalf("轮播脚本被注入 %d 份，应恰好 1 份（复制源码会让页面上有两个轮播实现）", got)
	}
}

// TestValidateRejectsInvalidValues 守属性校验：非法枚举与越界值在编译期报错，
// 而不是渲染出一个静默失真的轮播。
func TestValidateRejectsInvalidValues(t *testing.T) {
	long := strings.Repeat("长", 121)
	cases := []struct{ name, props string }{
		{"没有卡片", `{"items":[]}`},
		{"图标区类型非法", `{"items":[{"visualType":"video"}]}`},
		{"图片地址非法", `{"items":[{"image":"javascript:alert(1)"}]}`},
		{"链接非法", `{"items":[{"link":"javascript:x"}]}`},
		{"打开方式非法", `{"items":[{"link":"https://a/b","linkTarget":"_parent"}]}`},
		{"遮罩越界", `{"items":[{"overlay":120}]}`},
		{"每屏张数超界", `{"items":[{"title":"A"}],"perView":9}`},
		{"间距越界", `{"items":[{"title":"A"}],"gap":200}`},
		{"标题过长", `{"items":[{"title":"` + long + `"}]}`},
	}

	w := infoboxcarousel.Widget
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			node := &core.Node{ID: "ifc", Type: "core.infoboxcarousel", Props: json.RawMessage(c.props)}
			if err := w.Validate(node, map[string]bool{}); err == nil {
				t.Fatalf("非法属性应被拒绝：%s", c.props)
			}
		})
	}

	node := &core.Node{ID: "ifc", Type: "core.infoboxcarousel", Props: json.RawMessage(threeCards)}
	if err := w.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("合法属性不应报错：%v", err)
	}
}

// previewCards 用于手工截图：image 是 media 字段，构建期只接受完整 HTTP(S) 地址
// （本地路径与 data: 都会被媒体校验拦下），所以截图时用 /tmp 上的临时静态服务供图。
// 文字与结构同 threeCards。
const previewCards = `{"items":[
	{"visualType":"number","iconText":"01.","title":"全程陪跑","subtitle":"服务流程","content":"从需求梳理到上线复盘，每个环节都有专人对接。","buttonText":"了解详情","link":"/about"},
	{"visualType":"icon","image":"http://127.0.0.1:8765/icon.svg","title":"快速交付","subtitle":"交付节奏","content":"标准模板加组件化拼装，常规页面按天交付。","buttonText":"查看案例","link":"https://example.com/cases","linkTarget":"_blank"},
	{"visualType":"background","image":"http://127.0.0.1:8765/bg.svg","overlay":45,"title":"随手可改","subtitle":"编辑体验","content":"画布上直接改文字，改完即发布，不必等开发排期。","buttonText":"开始搭建","link":"/start"}
],"perView":3,"gap":24,"showArrows":true,"showDots":true}`

// previewTheme 模拟主题令牌：产物组件 CSS 的令牌都有线上兜底值，但预览页没有主题
// 注入，给出与后台默认主题一致的一组值，截图才看得出真实观感。
const previewTheme = `:root{--sky-c-surface:#ffffff;--sky-c-surface-muted:#f3f4f6;--sky-c-text:#111827;--sky-c-text-mute:#6b7280;--sky-c-border:#e5e7eb;--sky-c-border-strong:#d1d5db;--sky-c-primary:#2563eb;--sky-c-on-primary:#ffffff;--sky-shadow-md:0 8px 24px rgba(0,0,0,.10);--sky-focus-ring:rgba(37,99,235,.35)}`

// TestRenderPreviewHTML 手工验收用：设置 IFC_PREVIEW_HTML 时导出一份页面
// （内联 CSS），供 headless Chrome 截图。平时不产生任何副作用。
func TestRenderPreviewHTML(t *testing.T) {
	out := os.Getenv("IFC_PREVIEW_HTML")
	if out == "" {
		t.Skip("设置 IFC_PREVIEW_HTML=<路径> 导出预览页")
	}
	cp := compileDoc(t, previewCards)
	html := strings.Join([]string{
		"<!doctype html><html lang=\"zh-CN\"><meta charset=\"utf-8\">",
		"<title>infoboxcarousel preview</title>",
		"<style>body{margin:0;padding:40px 32px;background:#f8fafc;font-family:system-ui,-apple-system,\"Noto Sans CJK SC\",sans-serif}</style>",
		"<style>" + previewTheme + "</style>",
		"<style>" + cp.CSS + "</style>",
		cp.HTML,
		"</html>",
	}, "\n")
	if err := os.WriteFile(out, []byte(html), 0o644); err != nil {
		t.Fatalf("写预览页失败: %v", err)
	}
}
