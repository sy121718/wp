package core

import (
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

	gotCSS, _, classes := ShareScopeRuleLists(css, html)
	name := classes["a"][0]
	if name == "" || len(classes["a"]) != 2 {
		t.Fatalf("两条不同声明的规则应各自得到共享类，得到 %v", classes["a"])
	}
	want := "@layer sky-base {\n." + classes["a"][0] + " .t {\n  color: red;\n}\n\n." + classes["a"][1] + " .t {\n  color: blue;\n}\n}"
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
