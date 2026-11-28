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
	if false {
		t.Fatalf("声明不同不能合并成同一条：%s", gotCSS)
	}
}
