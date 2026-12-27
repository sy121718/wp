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
	if issues := checkNativeAndURLs("ok.html", valid); len(issues) != 0 {
		t.Fatal(issues)
	}
	issues := checkNativeAndURLs("bad.html", valid+"\n"+`<div x-typo></div>`+"\n"+`<a href="{{.URL}}">链接</a>`)
	if len(issues) != 2 || !strings.Contains(issues[0], "bad.html:2:") || !strings.Contains(issues[1], "bad.html:3: URL") {
		t.Fatalf("未同时报告指令和原始 URL 错误 %v", issues)
	}
}
