package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	listEmptySpan     = regexp.MustCompile(`(?i)<td\b[^>]*\s:?colspan\s*=`)
	listLoopVar       = regexp.MustCompile(`(?:\{\{\s*range\s+(?:\w+\s*,\s*)?(\w+)\s*:=|\bx-for=["'](\w+)\s+in\s+)`)
	listLocalDrawer   = regexp.MustCompile(`(?s)<template\b[^>]*\s:?id=["'][^>]*>\s*<form\b[^>]*\b(?:x-drawer|data-write)\b`)
	listCatalog       = regexp.MustCompile(`(?s)(?:<tr\b[^>]*\bx-for=|\{\{\s*range\b[^{}]*\}\}\s*<(?:tr|div)\b).*?</(?:tr|div)>`)
	listLargeOption   = regexp.MustCompile(`<option\b[^>]*\bx-for=["']\w+\s+in\s+(?:\.(?:AllVariants|SKUCatalog|Warehouses|VariantOptions|Candidates)|candidates)["']`)
	listProjectSelect = regexp.MustCompile(`(?s)<select\b[^>]*\bname=["']project(?:Id)?["'][^>]*>`)
	listEmptyTitle    = regexp.MustCompile(`<tr>\s*<td x-empty-cell>\s*<div class="empty-state" role="status">\s*<p class="empty-title"(?: t="\w+">[^<{]+|>\{\{\s*[.\w]+\s*\}\})</p>\s*</div>\s*</td>\s*</tr>`)
	listRowDelete     = regexp.MustCompile(`(?s)<form\b[^>]*\bid="[^"]*-del-\{\{[^"]+"[^>]*>`)
	listRowLoop       = regexp.MustCompile(`(?s)\{\{\s*if\s+len\(([\w.]+)\)\s*==\s*0\s*\}\}\s*<tr\b[^>]*>\s*(?:<td x-empty-cell>\s*<div class="empty-state" role="status">\s*<p [^>]+>[^<]*</p>\s*</div>\s*</td>\s*)?</tr>\s*\{\{\s*else\s*\}\}\s*(?:<tr\s+x-for="\w+ in |\{\{\s*range\s+_,\s*\w+\s*:=\s*)([\w.]+)(?:"|\s*\}\})`)
	listManualAction  = regexp.MustCompile(`<td\s+class="row-actions"`)
	listComment       = regexp.MustCompile(`(?s)\{\*.*?\*\}|<!--.*?-->`)
)

// 只检查结构等价的写法。保留写表单的必填工程、带额外操作的空态和有专用响应文案的表单。
func listReuseIssues(src string, report func(int, string)) {
	src = listComment.ReplaceAllStringFunc(src, func(s string) string { return strings.Repeat(" ", len(s)) })
	for _, loc := range listEmptySpan.FindAllStringIndex(src, -1) {
		report(loc[0], "空态请用 x-table 配合 x-empty-cell 或 x-empty-row 自动计算列数")
	}
	for _, loc := range listCatalog.FindAllStringIndex(src, -1) {
		if listLargeOption.MatchString(src[loc[0]:loc[1]]) {
			report(loc[0], "明细行不要复制整份目录，复用同表单 datalist 和 data-options-from")
		}
	}
	for _, loc := range listLocalDrawer.FindAllStringIndex(src, -1) {
		tag, _, _ := strings.Cut(src[loc[0]:loc[1]], ">")
		for _, m := range listLoopVar.FindAllStringSubmatch(src[:loc[1]], -1) {
			name := m[1] + m[2]
			if strings.Contains(tag, "{{"+name+".") || strings.Contains(tag, ", "+name+".") {
				report(loc[0], "不要逐行输出本地表单抽屉，按需加载表单或共用提交按钮")
				break
			}
		}
	}
	for _, loc := range listProjectSelect.FindAllStringIndex(src, -1) {
		tag := src[loc[0]:loc[1]]
		if strings.Contains(tag, "x-field filter") || strings.Contains(tag, "data-auto-submit") {
			report(loc[0], "工程筛选请复用 projectFilter")
		}
	}
	for _, loc := range listEmptyTitle.FindAllStringIndex(src, -1) {
		report(loc[0], "仅含标题的标准空行请用 x-empty-row")
	}
	for _, loc := range listManualAction.FindAllStringIndex(src, -1) {
		report(loc[0], "表格操作列请用 actions 和 x-row-actions")
	}
	for _, loc := range listRowLoop.FindAllStringSubmatchIndex(src, -1) {
		if src[loc[2]:loc[3]] == src[loc[4]:loc[5]] {
			report(loc[0], "同一集合的列表空行请用 range 和 else")
		}
	}
	for _, loc := range listRowDelete.FindAllStringIndex(src, -1) {
		tag := src[loc[0]:loc[1]]
		if strings.Contains(tag, "hidden-form") && strings.Contains(tag, "data-write ") && strings.Contains(tag, "/delete") && !strings.Contains(tag, "data-msg-") {
			report(loc[0], "简单外置删除表单请用 x-action hidden")
		}
	}
}

func TestAdminListReuse(t *testing.T) {
	if err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		listReuseIssues(string(src), func(pos int, reason string) {
			t.Errorf("%s:%d %s", path, strings.Count(string(src[:pos]), "\n")+1, reason)
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestListReuseExamples(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want int
	}{
		{`<tr x-for="r in .Rows"><td><select><option x-for="w in .Warehouses"></option></select></td></tr>`, 1},
		{`<tr x-for="r in .Rows"><td><select><option x-for="w in r.Warehouses"></option></select></td></tr>`, 0},
		{`{{range _,a := .Accounts}}<template id="tpl-account-{{a.ID}}"><form data-write></form></template>{{end}}`, 1},
		{`<template id="tpl-product-{{p.ID}}"><form x-drawer></form></template>`, 0},
		{`<tr><td colspan="{{cols}}">暂无</td></tr>`, 1},
		{`<select x-field filter name="projectId"></select><td class="row-actions"></td>`, 2},
		{`{{if len(.Rows) == 0}}<tr x-empty-row t:title="none|暂无"></tr>{{else}}<tr x-for="row in .Rows"></tr>{{end}}`, 1},
		{`<tr><td x-empty-cell><div class="empty-state" role="status"><p class="empty-title" t="none">暂无</p></div></td></tr>`, 1},
		{`<form data-write id="tag-del-{{row.ID}}" class="hidden-form" action="/admin/tags/delete"></form>`, 1},
		{`{{if len(.A) == 0}}<tr x-empty-row></tr>{{else}}{{range _, row := .B}}{{end}}{{end}}`, 0},
		{`{* <select x-field filter name="project"> *}<select x-field name="project" required></select><td x-row-actions></td>`, 0},
	} {
		got := 0
		listReuseIssues(tc.src, func(int, string) { got++ })
		if got != tc.want {
			t.Errorf("%s 检出 %d 项，预期 %d", tc.src, got, tc.want)
		}
	}
}
