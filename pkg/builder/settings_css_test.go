package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
)

// compileSettingsCSSWith 编译一个只含单个标题的最小页面，返回产物 CSS。
//
// 为什么用真实组件集而不是空 Set：判据要证明「重置规则排在组件规则之前」，
// 没有组件规则就无从证明顺序。
func compileSettingsCSSWith(t *testing.T, settings string) string {
	t.Helper()
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	doc := `{"settings":` + settings + `,
		"root":[{"id":"h1","type":"core.heading","props":{"text":"标题","tag":"h2"}}]}`
	page, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	compiled, err := Compile(page, WithComponentSet(set))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return compiled.CSS
}

// cssBlockOf 取出某个选择器（整行精确匹配）的声明体。
//
// 精确到规则块而不是全文 contains：组件 CSS 里到处是 margin/padding，
// 全文匹配会让「body 到底有没有 margin:0」这个判据永远为真。
func cssBlockOf(t *testing.T, css, selector string) string {
	t.Helper()
	head := selector + " {\n"
	at := strings.Index(css, head)
	if at < 0 {
		t.Fatalf("产物 CSS 里没有 %q 规则块：\n%s", selector, css)
	}
	rest := css[at+len(head):]
	end := strings.Index(rest, "\n}")
	if end < 0 {
		t.Fatalf("%q 规则块未闭合", selector)
	}
	return rest[:end]
}

// TestCompiledCSSResetsBodyMargin 守「全宽页面四周的 8px 空白」。
//
// 用户报告：页面设置选「全宽」，所有组件离视口边缘仍有细小空白。
// 全宽模式正确地不输出 max-width/padding，空白来自浏览器默认 body { margin: 8px }。
// 判据：两种版心模式的产物里，body 规则块都必须显式写 margin: 0。
func TestCompiledCSSResetsBodyMargin(t *testing.T) {
	cases := []struct {
		mode     string
		settings string
	}{
		{LayoutFull, `{"layout":{"mode":"full"}}`},
		{LayoutBoxed, `{"layout":{"mode":"boxed","maxWidth":"1200px","safePadding":{"desktop":"24px"}}}`},
	}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			css := compileSettingsCSSWith(t, c.settings)
			body := cssBlockOf(t, css, "body")
			if !strings.Contains(body, "margin: 0") {
				t.Fatalf("body 规则块缺少 margin: 0：浏览器默认 8px 会吃掉全宽布局的贴边效果\n%s", body)
			}
			// 版心模式不同，但重置必须都在。
			if c.mode == LayoutBoxed && !strings.Contains(css, "body.sky-boxed .sky-section") {
				t.Fatal("定宽模式没有输出版心规则：断言的前提不成立")
			}
		})
	}
}

// TestCompiledCSSUsesBorderBox 守全站 border-box。
//
// 组件按 border-box 设计（宽度含 padding/border）；缺了这条全局规则，
// width:100% + padding 的元素会向外溢出容器（输入框、按钮、更多链接）。
// 判据：base 层有覆盖伪元素的 border-box 规则，且排在所有组件规则之前。
func TestCompiledCSSUsesBorderBox(t *testing.T) {
	css := compileSettingsCSSWith(t, `{"layout":{"mode":"full"}}`)

	const selector = "*, *::before, *::after"
	block := cssBlockOf(t, css, selector)
	if !strings.Contains(block, "box-sizing: border-box") {
		// 产物里可能有多条同名规则（如 prefers-reduced-motion 的兜底），
		// 取到第一条却没有声明，说明重置规则掉了或排到了后面。
		t.Fatalf("%q 的第一条规则块缺少 box-sizing: border-box（重置必须排在所有同名规则之前）\n%s", selector, block)
	}

	resetAt := strings.Index(css, "@layer sky-reset {")
	baseAt := strings.Index(css, "@layer sky-base {")
	boxAt := strings.Index(css, selector+" {")
	if resetAt < 0 || baseAt < 0 || boxAt < 0 {
		t.Fatalf("产物结构变了：resetAt=%d baseAt=%d boxAt=%d", resetAt, baseAt, boxAt)
	}
	if boxAt < resetAt || boxAt > baseAt {
		t.Fatal("border-box 规则应落在 @layer sky-reset 内（最低层，不抢组件层）")
	}
	// 必须排在第一条组件规则之前：reset 层是兜底，不能被组件层的内容挤到后面。
	if firstComp := strings.Index(css, ".sky-c-"); firstComp >= 0 && boxAt > firstComp {
		t.Fatalf("border-box 规则出现在组件规则之后（boxAt=%d firstComp=%d）：reset 层兜底失效", boxAt, firstComp)
	}
}

// TestCompiledCSSCascadeLayerParity 守全局 @layer 级联与画布局部样式一致：
// ThemeVarsCSS 元素规则、compileSettingsCSS 均落 sky-reset，节点高级覆写落 sky-local，
// 且预览态 <style data-node-style> 与整页输出同层结构，不再因未分层而颠倒优先级。
func TestCompiledCSSCascadeLayerParity(t *testing.T) {
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	doc := `{
		"settings":{"layout":{"mode":"boxed","maxWidth":"1200px"},"base":{"backgroundColor":"#fafafa"}},
		"root":[{"id":"h1","type":"core.heading","props":{
			"text":"分层标题","tag":"h2",
			"advanced":{"margin":{"desktop":{"top":"12px","right":"0px","bottom":"12px","left":"0px"}}}
		}}]
	}`
	page, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	theme := &ThemeSettings{Colors: ThemeColors{Background: "#ffffff"}}
	compiled, err := Compile(page, WithComponentSet(set), WithThemeSettings(theme), WithNodeStyles())
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !strings.HasPrefix(compiled.CSS, core.LayerOrderDecl) {
		t.Fatalf("产物缺少顶部层序声明 %q:\n%s", core.LayerOrderDecl, compiled.CSS)
	}
	if !strings.Contains(compiled.ThemeVarsCSS, "@layer sky-reset {") || !strings.Contains(compiled.ThemeVarsCSS, core.LayerOrderDecl) {
		t.Fatalf("ThemeVarsCSS 的元素基准规则必须先锁定层序并落 @layer sky-reset:\n%s", compiled.ThemeVarsCSS)
	}
	localIdx := strings.Index(compiled.CSS, "@layer sky-local {")
	if localIdx < 0 || !strings.Contains(compiled.CSS[localIdx:], "margin: 12px 0px 12px 0px;") {
		t.Fatalf("节点级 Advanced 规则应落入 @layer sky-local:\n%s", compiled.CSS)
	}
	nodeCSS := compiled.NodeStyles["h1"]
	if !strings.Contains(nodeCSS, "@layer sky-base {") || !strings.Contains(nodeCSS, "@layer sky-local {") {
		t.Fatalf("画布节点样式应保留 @layer sky-base / sky-local 分层（与发布态同口径）:\n%s", nodeCSS)
	}
}

// TestCompiledCSSStopsMobileTextInflation 守 html 的移动端文字缩放重置。
//
// 移动端 Safari 默认 text-size-adjust: auto 会在横屏放大正文；站点布局按
// CSS 像素控制，自动放大等于布局跳变。Safari 15 只认前缀写法，两条都要在。
func TestCompiledCSSStopsMobileTextInflation(t *testing.T) {
	css := compileSettingsCSSWith(t, `{"layout":{"mode":"full"}}`)
	block := cssBlockOf(t, css, "html")
	for _, want := range []string{"-webkit-text-size-adjust: 100%", "text-size-adjust: 100%"} {
		if !strings.Contains(block, want) {
			t.Fatalf("html 规则块缺少 %q：移动端会自动放大正文\n%s", want, block)
		}
	}
	if strings.Count(block, "text-size-adjust") < 2 {
		t.Fatalf("html 规则块只写了一种 text-size-adjust 写法：Safari 基线内必须成对\n%s", block)
	}
}

// TestCompiledCSSFullWidthNoRedundantRule 守全宽模式不输出冗余的页面主体宽度规则。
//
// 判据：body 默认即视口 100% 宽，全宽模式只给 body 挂 sky-full 类，不再输出
// body.sky-full { width: 100%; max-width: none }；否则所有全宽页面的产物字节都会变化
// （AGENTS.md 不变量 5）。定宽模式同样不得混入 body.sky-full。
func TestCompiledCSSFullWidthNoRedundantRule(t *testing.T) {
	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}

	fullPage, err := ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"标题","tag":"h2"}}]}`))
	if err != nil {
		t.Fatalf("ParsePage(full): %v", err)
	}
	fullCompiled, err := Compile(fullPage, WithComponentSet(set))
	if err != nil {
		t.Fatalf("Compile(full): %v", err)
	}
	hasFullClass := false
	for _, cls := range fullCompiled.BodyClasses {
		if cls == "sky-full" {
			hasFullClass = true
		}
	}
	if !hasFullClass {
		t.Fatalf("全宽模式 BodyClasses 缺少 sky-full: %v", fullCompiled.BodyClasses)
	}
	if strings.Contains(fullCompiled.CSS, "body.sky-full") {
		t.Fatalf("全宽模式不应输出 body.sky-full 冗余规则:\n%s", fullCompiled.CSS)
	}
	if strings.Contains(fullCompiled.CSS, "body.sky-boxed") {
		t.Fatalf("全宽模式不应输出定宽版心规则:\n%s", fullCompiled.CSS)
	}

	boxedCSS := compileSettingsCSSWith(t, `{"layout":{"mode":"boxed","maxWidth":"1200px"}}`)
	if strings.Contains(boxedCSS, "body.sky-full") {
		t.Fatalf("定宽模式不应输出 body.sky-full 规则:\n%s", boxedCSS)
	}
}

// TestCompiledCSSPixelWidthCapPassesMultideviceGuard 守全宽页 + 固定像素节点宽度在多端守卫下零违规。
func TestCompiledCSSPixelWidthCapPassesMultideviceGuard(t *testing.T) {
	t.Setenv(CSSGuardModeEnv, CSSGuardModeError)

	set, err := templates.NewComponentSet("../../internal/templates/components")
	if err != nil {
		t.Fatalf("NewComponentSet: %v", err)
	}
	doc := `{"settings":{"layout":{"mode":"full"}},
		"root":[{"id":"h1","type":"core.heading","props":{
			"text":"宽标题","tag":"h2",
			"advanced":{
				"width":{"desktop":"1260px","mobile":"100%"},
				"minWidth":{"desktop":"480px","tablet":"0px"}
			}
		}}]}`
	page, err := ParsePage([]byte(doc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	compiled, err := Compile(page, WithComponentSet(set))
	if err != nil {
		t.Fatalf("SKY_CSS_GUARD=error 下固定像素节点宽度应经 min(100%%, ...) 封顶通过守卫，实际报错: %v", err)
	}
	for _, want := range []string{
		"width: min(100%, 1260px);",
		"min-width: min(100%, 480px);",
		"min-width: 0px;",
		"width: 100%;",
	} {
		if !strings.Contains(compiled.CSS, want) {
			t.Errorf("编译产物 CSS 缺少 %q:\n%s", want, compiled.CSS)
		}
	}
}
