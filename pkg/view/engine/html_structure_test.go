package engine

import (
	"strings"
	"testing"
)

func TestCompileHTMLContentModels(t *testing.T) {
	set := NewSet(NewInMemLoader())
	for _, tc := range []struct{ src, bad string }{
		{"<table>\n{* 注释 *}\n<thead><th>错位</th></thead></table>", "<th>"},
		{"<tr> {* 注释 *} <div>错位</div></tr>", "<div>"},
		{"<ul>{{range .Items}}<li>x</li>{{else}}<p>空</p>{{end}}</ul>", "<ul>"},
		{"<table>正文</table>", "<table>"},
		{"<tr><td>{{if ok}}<table><td>错位</td></table>{{end}}</td></tr>", "<td>"},
		{"<a href='/x'><span><button>提交</button></span></a>", "<a>"},
		{"<button><a href='/x'>链接</a></button>", "<button>"},
		{"<form><fieldset><form></form></fieldset></form>", "<form>"},
		{"<div><option>错位</option></div>", "<option>"},
		{"<div><summary>标题</summary></div>", "<summary>"},
		{"<button><span tabindex='0'>焦点</span></button>", "<button>"},
		{"<picture><source srcset='a.webp'><img src='b.jpg' alt=''></picture>", ""},
		{"<div><source src='a'></div>", "<source>"},
		{"<select><div><optgroup label='组'><div><option>值</option></div></optgroup></div></select>", ""},
		{"<td>独立片段</td>", ""},
		{"<table><tr><td>1<td>2<tr><td>3</table>", ""},
		{"<dl><div><dt>值<dd>0</div></dl>", ""},
		{"<ol><li>1<li>2</ol>", ""},
		{"<select><optgroup label='组'><option>1<option>2</select>", ""},
		{"<form><template><form></form></template></form>", ""},
		{"<table><script>let x = '<div>'</script><!-- <div> --></table>", ""},
		{"<textarea><tr></textarea><style>/* <td> */</style>", ""},
		{`<tr title="{{ a > b ? "<div>" : "}}" }}"><td>{{ text }}</td></tr>`, ""},
		{`<table>{{if a}}<tr><td>一</td></tr>{{else}}<tr><td>二</td></tr>{{end}}</table>`, ""},
	} {
		_, err := set.Parse("fragment.html", tc.src)
		if tc.bad == "" && err != nil || tc.bad != "" && (err == nil || !strings.Contains(err.Error(), tc.bad)) {
			t.Errorf("%s 期望 %q，实际 %v", tc.src, tc.bad, err)
		}
	}
}

func TestCompileHTMLBlockContext(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("layout.html", `<ul>{{block rows()}}{{end}}</ul>`)
	loader.Set("parts.html", `{{block cell()}}<td>值</td>{{end}}{{block wrap()}}<ul>{{yield content}}</ul>{{end}}{{block attrs()}}class="x"{{end}}`)
	set := NewSet(loader)
	for _, tc := range []struct{ src, bad string }{
		{`{{extends "layout.html"}}{{block rows()}}<div>错位</div>{{end}}`, "<ul>"},
		{`{{extends "layout.html"}}{{block rows()}}<li>正确</li>{{end}}`, ""},
		{`{{import "parts.html"}}<table>{{yield cell()}}</table>`, "<td>"},
		{`{{import "parts.html"}}<tr {{yield attrs()}}>{{yield cell()}}</tr>`, ""},
		{`{{import "parts.html"}}{{yield wrap() content}}<div></div>{{end}}`, "<ul>"},
		{`{{import "parts.html"}}{{yield wrap() content}}<li></li>{{end}}`, ""},
	} {
		_, err := set.Parse("page.html", tc.src)
		if tc.bad == "" && err != nil || tc.bad != "" && (err == nil || !strings.Contains(err.Error(), tc.bad)) {
			t.Errorf("%s 期望 %q，实际 %v", tc.src, tc.bad, err)
		}
	}
}

func TestHTMLIncludesFollowImportedBlocks(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("parts/list.html", `{{block rows()}}{{include "item.html"}}{{end}}`)
	set := NewSet(loader)
	templates := map[string]*Template{}
	for name, src := range map[string]string{
		"parts/item.html": `<li>{{if .Children}}<ul>{{include "item.html"}}</ul>{{end}}</li>`,
		"ok.html":         `{{import "parts/list.html"}}<ul>{{yield rows()}}</ul>`,
		"bad.html":        `{{import "parts/list.html"}}<table>{{yield rows()}}</table>`,
	} {
		tpl, err := set.Parse(name, src)
		if err != nil {
			t.Fatal(err)
		}
		templates[tpl.Name] = tpl
	}
	if err := templates["/ok.html"].CheckHTMLIncludes(templates); err != nil {
		t.Fatal(err)
	}
	if err := templates["/bad.html"].CheckHTMLIncludes(templates); err == nil || !strings.Contains(err.Error(), "<li>") || !strings.Contains(err.Error(), "parts/item.html:1") {
		t.Fatalf("没有沿导入块校验相对路径片段，得到 %v", err)
	}
}

// 第一个 yieldSlot 的上下文合法，第二处不合法。子块不能消耗父块的同名插槽。
func TestHTMLSlotContext(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("parts.html", `{{block inner()}}<table>{{yieldSlot("item")}}</table>{{end}}
{{block outer()}}{{yield inner()}}<ul>{{yieldSlot("item")}}</ul>{{end}}
{{block twice()}}<ul>{{yieldSlot("item")}}</ul><tr>{{yieldSlot("item")}}</tr>{{end}}`)
	set := NewSet(loader)
	const prefix = `{{import "parts.html"}}{{slotOpen("item")}}<li>内容</li>{{slotClose()}}`
	if _, err := set.Parse("outer.html", prefix+`{{yield outer()}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := set.Parse("twice.html", prefix+`{{yield twice()}}`); err == nil || !strings.Contains(err.Error(), "<tr>") {
		t.Fatalf("应校验全部插槽输出位置，得到 %v", err)
	}
}
