package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckNativeFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	const file = "局部 表单.html"
	for _, tt := range []struct{ src, problem string }{
		{`{{include "未加载的模板.html" .}}<input x-field id="name" label="姓名">`, ""},
		{`<dl><div x-data-item label="ID"></div></dl>`, ""},
		{`<table><div x-data-item label="ID"></div></table>`, "table"},
		{`<div x-wirte></div>`, "x-wirte"},
		{`<button x-field></button>`, "x-field"},
		{`<form x-write id="save"></form>`, "action"},
		{`<input :value=".Name" value="重复">`, "value"},
	} {
		if err := os.WriteFile(file, []byte("{* 示例\n<div x-typo></div> *}\n"+tt.src), 0600); err != nil {
			t.Fatal(err)
		}
		err := checkNativeFile(file)
		if tt.problem == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.HasPrefix(err.Error(), filepath.Join(dir, file)+":3:1: ") || !strings.Contains(err.Error(), tt.problem) {
			t.Errorf("%s 应定位第 3 行并指出 %s，实际 %v", tt.src, tt.problem, err)
		}
	}
}

func TestURLGateReportsDirectiveFailures(t *testing.T) {
	const valid = `{* <div x-typo></div> *}<a :href=".URL">链接</a>`
	dir := t.TempDir()
	writeTemplate(t, dir, "ok.html", valid)
	writeTemplate(t, dir, "bad.html", valid+"\n"+`<div x-typo></div>`+"\n"+`<a href="{{.URL}}">链接</a>`)
	issues, checked, err := run(dir, []string{dir}, true, []string{".html"}, nil, nil)
	if err != nil || checked != 2 {
		t.Fatalf("检查数量 %d，错误 %v", checked, err)
	}
	if len(issues) != 2 || !strings.Contains(issues[0], "bad.html:2:") || !strings.Contains(issues[1], "bad.html:3: URL") {
		t.Fatalf("未同时报告指令和原始 URL 错误 %v", issues)
	}
}

func TestNativeGateResolvesImportedHTML(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "item.html", `{{block item()}}<div>编号</div>{{end}}`)
	writeTemplate(t, dir, "page.html", `{{import "item.html"}}<table>{{yield item()}}</table>`)
	writeTemplate(t, dir, "good.html", `{{import "item.html"}}<article>{{yield item()}}</article>`)
	issues, checked, err := run(dir, []string{dir}, true, []string{".html"}, nil, nil)
	if err != nil || checked != 3 || len(issues) != 1 || !strings.Contains(issues[0], "table") {
		t.Fatalf("跨文件父子结构检查数量 %d，问题 %v，错误 %v", checked, issues, err)
	}
}

func TestNativeGateChecksIncludedHTMLInCaller(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "page.html", `<table>{{include "row.html"}}</table>`)
	writeTemplate(t, dir, "row.html", `<div>内容</div>`)
	writeTemplate(t, dir, "testdata/page.html", `<article>{{include "../row.html"}}</article>`)
	issues, checked, err := run(dir, []string{dir}, true, []string{".html"}, nil, nil)
	if err != nil || checked != 3 || len(issues) != 1 || !strings.Contains(issues[0], "page.html:1:") || !strings.Contains(issues[0], "table") {
		t.Fatalf("跨文件 include 结构检查数量 %d，问题 %v，错误 %v", checked, issues, err)
	}
}

func TestNativeGateIncludesSharedHTML(t *testing.T) {
	dir, shared := t.TempDir(), t.TempDir()
	writeTemplate(t, dir, "page.html", `<ul>{{include "/ui/item.html"}}</ul>`)
	writeTemplate(t, shared, "ui/item.html", `<div>内容</div>`)
	issues, checked, err := run(dir, []string{dir, shared}, true, []string{".html"}, nil, nil)
	if err != nil || checked != 1 || len(issues) != 1 || !strings.Contains(issues[0], "ul") {
		t.Fatalf("跨模板根 include 检查数量 %d，问题 %v，错误 %v", checked, issues, err)
	}
}
