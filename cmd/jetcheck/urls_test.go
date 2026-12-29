package main

import (
	"strings"
	"testing"
)

func TestURLAttributes(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		issues       int
	}{
		{"裸插值", `<a href="{{ .URL }}">`, 1},
		{"局部读取裸地址", `<button data-read-src="{{ .URL }}">`, 1},
		{"局部读取安全地址", `<button data-read-src="{{ safeURL(.URL) }}">`, 0},
		{"单引号", `<img src='{{ .Image }}'>`, 1},
		{"无引号", `<form action={{ .URL }}>`, 1},
		{"大小写", `<a HREF="{{ .URL }}">`, 1},
		{"调用", `<a href="{{ safeURL(.URL) }}">`, 0},
		{"管道", `<a href="{{ .URL | safeURL }}">`, 0},
		{"伪管道", `<a href="{{ .URL | safeURL | unsafe }}">`, 1},
		{"字符串伪装", `<a href="{{ sprintf("safeURL(%s)", .URL) }}">`, 1},
		{"前缀拼接", `<a href="java{{ safeURL(.URL) }}">`, 1},
		{"后缀拼接", `<a href="{{ safeURL(.URL) }}script:alert(1)">`, 1},
		{"完整URL", `<a href="{{ safeURL(sprintf("/x/%s", .ID)) }}">`, 0},
		{"条件分支", `<a href="{{ if .URL }}{{ safeURL(.URL) }}{{ else }}#{{ end }}">`, 0},
		{"分支漏保护", `<a href="{{ if .URL }}{{ .URL }}{{ else }}#{{ end }}">`, 1},
		{"仅检查真实属性", `<div data-href="{{ .URL }}" title='href="{{ .URL }}"'>`, 0},
		{"HTML注释", `<!-- <a href="{{ .URL }}"> -->`, 0},
		{"Jet注释", `{* <a href="{{ .URL }}"> *}`, 0},
		{"脚本文本", `<script>const x = '<a href="{{ .URL }}">';</script>`, 0},
		{"普通文本", `href="{{ .URL }}"`, 0},
		{"固定URL", `<a href="/admin/orders">`, 0},
		{"条件紧贴属性名", `<a {{if .Show}}href="{{ .URL }}"{{end}}>`, 1},
		{"条件紧贴受保护属性", `<a {{if .Show}}href="{{ safeURL(.URL) }}"{{end}}>`, 0},
		{"动态标签", `<{{ .Tag }} href="{{ .URL }}">`, 1},
		{"表达式含结束符", `<a href="{{ safeURL(sprintf("/%s}}", .ID)) }}">`, 0},
		{"多行表达式", "<a href=\"{{\n .URL\n}}\">", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkURLAttributes("page.html", stripJetComments(tc.source))
			if len(got) != tc.issues {
				t.Fatalf("issues=%v，期望 %d", got, tc.issues)
			}
		})
	}
}

func TestRunBlocksUnsafeURL(t *testing.T) {
	dir := t.TempDir()
	writeTemplate(t, dir, "bad.html", "<p>ok</p>\n<a href=\"{{ .URL }}\">")
	issues, _, err := run(dir, []string{dir}, false, []string{".html"}, nil, nil)
	if err != nil || len(issues) != 1 || !strings.Contains(issues[0], "bad.html:2:") || !strings.Contains(issues[0], "safeURL") {
		t.Fatalf("URL问题必须带行号进入阻断清单：issues=%v err=%v", issues, err)
	}
}
