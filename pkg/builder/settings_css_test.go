package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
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

	baseAt := strings.Index(css, "@layer sky-base {")
	boxAt := strings.Index(css, selector+" {")
	if baseAt < 0 || boxAt < 0 {
		t.Fatalf("产物结构变了：baseAt=%d boxAt=%d", baseAt, boxAt)
	}
	if boxAt < baseAt {
		t.Fatal("border-box 规则掉到了 @layer sky-base 之外：层优先级会变，组件覆盖关系失效")
	}
	// 必须排在第一条组件规则之前：base 层是兜底，不能被组件层的内容挤到后面。
	if firstComp := strings.Index(css, ".sky-c-"); firstComp >= 0 && boxAt > firstComp {
		t.Fatalf("border-box 规则出现在组件规则之后（boxAt=%d firstComp=%d）：base 层兜底失效", boxAt, firstComp)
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
