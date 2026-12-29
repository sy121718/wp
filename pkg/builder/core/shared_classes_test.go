package core

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestShareScopeRuleListsCollapsesMergedSelectors(t *testing.T) {
	css := strings.Join([]string{
		"@layer sky-base {",
		".sky-c-a .lbl, .sky-c-b .lbl {\n  min-width: 0;\n}",
		"",
		".sky-c-a {\n  display: flex;\n}",
		"}",
	}, "\n")
	html := `<div class="sky-c-a x"><span class="sky-c-a-child"></span></div><div class="sky-c-b x"></div>`

	gotCSS, gotHTML, classes := ShareScopeRuleLists(css, html)
	if len(classes) != 2 {
		t.Fatalf("共享类映射应覆盖两个节点，得到 %v", classes)
	}
	name := classes["a"][0]
	if name != classes["b"][0] {
		t.Fatalf("同族规则应共享同一个类名，得到 %q / %q", name, classes["b"][0])
	}
	if strings.Contains(gotCSS, ".sky-c-a .lbl") || strings.Contains(gotCSS, ".sky-c-b .lbl") {
		t.Fatalf("选择器列表应被共享类替换：%s", gotCSS)
	}
	if !strings.Contains(gotCSS, "."+name+" .lbl {") {
		t.Fatalf("共享类选择器缺失：%s", gotCSS)
	}
	if strings.Count(gotCSS, "."+name) != 1 {
		t.Fatalf("同族规则只应剩一条：%s", gotCSS)
	}
	if !strings.Contains(gotCSS, ".sky-c-a {") {
		t.Fatalf("单选择器规则不该被改动：%s", gotCSS)
	}
	if !strings.Contains(gotHTML, `class="sky-c-a x `+name) || !strings.Contains(gotHTML, `class="sky-c-b x `+name) {
		t.Fatalf("共享类没有补到节点根上：%s", gotHTML)
	}
	if strings.Contains(gotHTML, `class="sky-c-a-child sky-s-`) {
		t.Fatalf("子元素的类不该被当成节点根：%s", gotHTML)
	}
}

func TestShareScopeRuleListsSkipsUnsafeShapes(t *testing.T) {
	css := strings.Join([]string{
		"@layer sky-base {",
		".sky-c-a .x .sky-c-b, .sky-c-c .x .sky-c-b {\n  color: red;\n}",
		"",
		".sky-c-a .m, .sky-c-c .n {\n  color: red;\n}",
		"}",
	}, "\n")
	html := `<div class="sky-c-a"></div><div class="sky-c-c"></div>`

	gotCSS, gotHTML, classes := ShareScopeRuleLists(css, html)
	if classes != nil {
		t.Fatalf("多作用域与异后缀选择器组都不该折叠，得到 %v", classes)
	}
	if gotCSS != css || gotHTML != html {
		t.Fatal("跳过时不应改动输入")
	}
}

func TestShareScopeRuleListsHandlesMediaAndIsDeterministic(t *testing.T) {
	css := strings.Join([]string{
		"@layer sky-base {",
		"@media (max-width: 767px) {",
		".sky-c-a .t, .sky-c-b .t {\n  font-size: 12px;\n}",
		"}",
		"}",
	}, "\n")
	html := `<div class="sky-c-a"></div><div class="sky-c-b"></div>`

	firstCSS, firstHTML, first := ShareScopeRuleLists(css, html)
	secondCSS, secondHTML, second := ShareScopeRuleLists(css, html)
	if firstCSS != secondCSS || firstHTML != secondHTML || first["a"][0] != second["a"][0] {
		t.Fatal("同一输入必须得到同一共享类名与同一产物")
	}
	if !strings.Contains(firstCSS, "@media (max-width: 767px) {") {
		t.Fatalf("at-rule 外壳必须保留：%s", firstCSS)
	}
	name := first["a"][0]
	if strings.Count(firstCSS, "."+name+" .t") != 1 {
		t.Fatalf("媒体查询内的同族规则应折叠成一条：%s", firstCSS)
	}
}

func TestShareScopeRuleListsKeepsDistinctDeclarations(t *testing.T) {
	css := strings.Join([]string{
		"@layer sky-base {",
		".sky-c-a .t, .sky-c-b .t {\n  color: red;\n}",
		"",
		".sky-c-a .t, .sky-c-b .t {\n  color: blue;\n}",
		"}",
	}, "\n")
	html := `<div class="sky-c-a"></div><div class="sky-c-b"></div>`

	gotCSS, gotHTML, classes := ShareScopeRuleLists(css, html)
	if len(classes["a"]) != 1 || len(classes["b"]) != 1 || classes["a"][0] != classes["b"][0] || strings.Count(gotHTML, "sky-s-") != 2 {
		t.Fatalf("声明不同但成员相同的规则应在每个节点只挂一个类，得到 %v，%s", classes, gotHTML)
	}
	want := strings.ReplaceAll(css, ".sky-c-a .t, .sky-c-b .t", "."+classes["a"][0]+" .t")
	if gotCSS != want {
		t.Fatalf("声明不同不能合并成同一条：\n got=%q\nwant=%q", gotCSS, want)
	}
}

// 同一份声明在不同断点覆盖的成员可能不同：扁平化时若只按「后缀+声明」定族，
// 窄断点里较少的成员集合会把类共享给集合外的节点，让它们命中本不该命中的声明。
func TestShareScopeRuleListsNeverLeaksAClassAcrossScopeSets(t *testing.T) {
	css := strings.Join([]string{
		".sky-c-a .t, .sky-c-b .t, .sky-c-c .t, .sky-c-d .t {\n  display: block;\n}",
		"",
		"@media (max-width: 767px) {",
		".sky-c-a .t, .sky-c-b .t {\n  display: none;\n}",
		"",
		".sky-c-c .t, .sky-c-d .t {\n  display: block;\n}",
		"}",
	}, "\n")
	html := `<div class="sky-c-a"></div><div class="sky-c-b"></div><div class="sky-c-c"></div><div class="sky-c-d"></div>`

	gotCSS, _, classes := ShareScopeRuleLists(css, html)
	if len(classes["a"]) != 2 || len(classes["c"]) != 2 {
		t.Fatalf("基础规则与断点规则应各给一个类：a=%v c=%v", classes["a"], classes["c"])
	}
	if classes["a"][0] != classes["b"][0] || classes["c"][0] != classes["d"][0] {
		t.Fatalf("成员集合相同的规则应共享同一个类：%v", classes)
	}

	media := gotCSS[strings.Index(gotCSS, "@media (max-width: 767px) {"):]
	lines := strings.Split(media, "\n")
	classOf := func(decl string) string {
		for i, line := range lines {
			if !strings.Contains(line, decl) || i == 0 {
				continue
			}
			sel := strings.TrimSpace(lines[i-1])
			sel = strings.TrimSuffix(sel, " .t {")
			return strings.TrimPrefix(sel, ".")
		}
		return ""
	}
	blockName := classOf("display: block;")
	noneName := classOf("display: none;")
	if blockName == "" || noneName == "" {
		t.Fatalf("手机断点应保留两条规则：%s", gotCSS)
	}
	if containsString(classes["a"], blockName) || containsString(classes["b"], blockName) {
		t.Fatalf("a/b 不该拿到 c/d 的 block 类 %q：%v", blockName, classes)
	}
	if containsString(classes["c"], noneName) || containsString(classes["d"], noneName) {
		t.Fatalf("c/d 不该拿到 a/b 的 none 类 %q：%v", noneName, classes)
	}
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func TestShareScopeRuleListsMatchesWholeClassTokens(t *testing.T) {
	const css = ".sky-c-ref, .sky-c-extra { opacity: .62; }"
	const prefix = `<!-- <i class="sky-c-ref"> --><script>let str = 'class="sky-c-ref"'</script><i data-class="sky-c-extra" class="sky-c-ref2"></i><i class="not-sky-c-ref"></i>`
	const html = prefix + "<section title='a > b' class=\"sky-globalref\tsky-c-ref other\"></section><div class='extra sky-c-extra'></div><div class=\"  sky-c-extra\"></div>"
	gotCSS, gotHTML, classes := ShareScopeRuleLists(css, html)
	if len(classes["ref"]) != 1 || len(classes["extra"]) != 1 {
		t.Fatalf("没有折叠相同样式：%v", classes)
	}
	name := classes["ref"][0]
	if !strings.Contains(gotCSS, "."+name+" { opacity: .62; }") || !strings.HasPrefix(gotHTML, prefix) ||
		!strings.Contains(gotHTML, "sky-c-ref other "+name+"\"") || !strings.Contains(gotHTML, "extra sky-c-extra "+name+"'") || strings.Count(gotHTML, name) != 3 {
		t.Fatalf("共享类未覆盖全部真实根或误改非节点属性：%s\n%s", gotCSS, gotHTML)
	}
}

func TestShareScopeRuleListsRespectsWrappedReferenceAncestry(t *testing.T) {
	const css = ".sky-c-ref .text, .sky-c-child .text { opacity: .62; }"
	const html = `<section class="sky-globalref sky-c-ref"><div><div class="extra sky-c-child"><span class="text"></span></div></div></section>`
	if c, h, classes := ShareScopeRuleLists(css, html); c != css || h != html || classes != nil {
		t.Fatalf("含祖先和后代两种作用域的规则不能折叠：%s\n%s", c, h)
	}
}

// 同一成员集合只挂一份类。不同后缀和不同层的选择器仍在自己的位置，声明顺序不变。
func TestShareScopeRuleListsReusesMembersAcrossLayers(t *testing.T) {
	const css = `@layer sky-base {
  .sky-c-a, .sky-c-b, .sky-c-a { color: red; }
  .sky-c-b > :is(.title,.label), .sky-c-a > :is(.title,.label) { color: blue; }
  .sky-c-b { color: orange; }
}
@layer sky-local {
 @media (max-width: 767px) {
  .sky-c-a:hover, .sky-c-b:hover { color: green; }
  .sky-c-b .title, .sky-c-a .title { color: red; }
 }
}`
	const html = `<div class="sky-c-a"></div><article class='sky-c-b item'></article><article class='item sky-c-b'></article>`
	out, markup, classes := ShareScopeRuleLists(css, html)
	if len(classes) != 2 || len(classes["a"]) != 1 || len(classes["b"]) != 1 || classes["a"][0] != classes["b"][0] {
		t.Fatalf("同一组成员应共享一个类: %v", classes)
	}
	name := classes["a"][0]
	want := strings.NewReplacer(".sky-c-a, .sky-c-b, .sky-c-a", "."+name,
		".sky-c-b > :is(.title,.label), .sky-c-a > :is(.title,.label)", "."+name+" > :is(.title,.label)",
		".sky-c-a:hover, .sky-c-b:hover", "."+name+":hover",
		".sky-c-b .title, .sky-c-a .title", "."+name+" .title").Replace(css)
	if out != want || markup != strings.NewReplacer(`">`, " "+name+`">`, `'>`, " "+name+`'>`).Replace(html) {
		t.Fatalf("规则位置、后缀或重复实例挂类异常: %s\n%s", out, markup)
	}
}

func TestShareScopeRuleListsChecksEachSuffixBeforeReuse(t *testing.T) {
	const html = `<div class="sky-c-a"><div class="sky-c-b"></div></div>`
	const unchanged = `.sky-c-a .label, .sky-c-b .label { display: block; }
.sky-c-b, .sky-c-b { color: red; }
.sky-c-a, .sky-c-missing { color: green; }`
	out, markup, classes := ShareScopeRuleLists(".sky-c-a, .sky-c-b { display: flex; }\n"+unchanged, html)
	if len(classes["a"]) != 1 || len(classes["b"]) != 1 || out != "."+classes["a"][0]+" { display: flex; }\n"+unchanged || strings.Count(markup, "sky-s-") != 2 {
		t.Fatalf("不得复用未通过祖先、成员数量或根校验的规则: %s\n%s", out, markup)
	}
}

func TestShareScopeRuleListsPreservesExistingClass(t *testing.T) {
	const css = `.sky-c-a,.sky-c-b { color: blue; }`
	const html = `<div class="sky-c-a"></div><div class="sky-c-b"></div>`
	_, _, first := ShareScopeRuleLists(css, html)
	taken := first["a"][0]
	for _, c := range []struct{ extraCSS, extraHTML string }{
		{"." + taken + " { opacity: 0; }", ""},
		{"", `<aside class="` + taken + `"></aside>`},
	} {
		out, markup, classes := ShareScopeRuleLists(css+c.extraCSS, html+c.extraHTML)
		if len(classes["a"]) != 1 || classes["a"][0] == taken || !strings.HasSuffix(out, c.extraCSS) || !strings.HasSuffix(markup, c.extraHTML) {
			t.Fatalf("共享类误用了已有名称 %q: %s\n%s", taken, out, markup)
		}
	}
}

// 固定相同的节点集合，每个后缀一条不同规则，模拟同组件列表发布。
func BenchmarkShareScopeRuleListsRepeated(b *testing.B) {
	for _, count := range []int{16, 128, 512} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			var style, markup strings.Builder
			for i := range count {
				fmt.Fprintf(&markup, `<div class="sky-c-card%d"></div>`, i)
			}
			for j := range 20 {
				for i := range count {
					if i > 0 {
						style.WriteString(", ")
					}
					fmt.Fprintf(&style, ".sky-c-card%d .item%d", i, j)
				}
				fmt.Fprintf(&style, " { order: %d; }\n", j)
			}
			css, html := style.String(), markup.String()
			out, rendered, classes := ShareScopeRuleLists(css, html)
			if len(classes) != count || strings.Count(out, "order:") != 20 {
				b.Fatal("重复组件匹配异常")
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(css) + len(html)))
			for b.Loop() {
				ShareScopeRuleLists(css, html)
			}
			b.ReportMetric(float64(len(rendered)), "html-B")
		})
	}
}

func TestShareScopeRuleListsSkipsEscapesAndComments(t *testing.T) {
	const prefix = `.sky-c-a\, .sky-c-b\, .sky-c-c { color: red; }
.sky-c-a界, .sky-c-b界 { color: orange; }
.sky-c-a/*b*/, .sky-c-b/*b*/ { display: block; }
:root { /* } .sky-c-a, .sky-c-b { */ --name: "}"; }
`
	const html = `<div class="sky-c-a"></div><div class="sky-c-b"></div>`
	got, _, classes := ShareScopeRuleLists(prefix+".sky-c-b, .sky-c-a { color: green; }", html)
	if len(classes["a"]) != 1 || got != prefix+"."+classes["a"][0]+" { color: green; }" {
		t.Fatalf("复杂作用域或注释被误改写: %s", got)
	}
}
