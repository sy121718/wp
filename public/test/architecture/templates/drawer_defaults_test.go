package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

var nestedFill = regexp.MustCompile(`\bfill\s*\(\s*t\s*\(`)
var splitFormEnd = regexp.MustCompile(`\{\{-?\s*if\s+[^{}]+?\}\}\s*</form\s*>`)

// 检查抽屉默认值、表单关联和取词。独立标题、附加权限和自定义正文仍由模板声明。
func drawerAndFormIssues(src string, report func(int, string)) {
	masked := []byte(src)
	for _, loc := range jetActions.FindAllStringIndex(src, -1) {
		if !strings.HasPrefix(src[loc[0]:], "{*") && !strings.HasPrefix(src[loc[0]:], "<!--") {
			if nestedFill.MatchString(src[loc[0]:loc[1]]) {
				report(loc[0], "取词时直接向 t 传具名参数")
			}
		}
		if strings.HasPrefix(src[loc[0]:], "{{if ") || strings.HasPrefix(src[loc[0]:], "{{ if ") {
			continue
		}
		for i := loc[0]; i < loc[1]; i++ {
			masked[i] = '_'
		}
	}
	for _, loc := range splitFormEnd.FindAllIndex(masked, -1) {
		report(loc[0], "表单请在同一分支内闭合，批量勾选可用 check-form 和 form 关联")
	}
	for _, loc := range jetActions.FindAllStringIndex(src, -1) {
		for i := loc[0]; i < loc[1]; i++ {
			masked[i] = ' '
		}
	}
	bulkForms := map[string]bool{}
	type actionForm struct {
		pos   int
		attrs map[string]string
	}
	var actions []actionForm
	z := html.NewTokenizer(strings.NewReader(string(masked)))
	for offset := 0; ; {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		pos := offset
		offset += len(z.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		if token.Data != "button" && token.Data != "form" {
			continue
		}
		attrs := map[string]string{}
		for _, attr := range token.Attr {
			attrs[attr.Key] = attr.Val
		}
		if token.Data == "form" {
			if _, ok := attrs["data-list-bulk"]; ok && attrs["id"] != "" {
				bulkForms[attrs["id"]] = true
			}
			if attrs["data-write-include"] != "" {
				actions = append(actions, actionForm{pos, attrs})
			}
			continue
		}
		if _, ok := attrs["x-drawer-trigger"]; !ok {
			continue
		}
		if attrs["type"] == "button" || attrs["class"] == "btn btn-sm" {
			report(pos, "抽屉触发器已提供 type=button 和 btn btn-sm")
		}
		key, _, _ := strings.Cut(attrs["t:title"], "|")
		if key != "" && (attrs["t"] == key || attrs["t:label"] == attrs["t:title"]) {
			report(pos, "抽屉标题与按钮同词时只声明一次")
		}
	}
	bulkActions := map[string]bool{}
	for _, form := range actions {
		attrs, pos := form.attrs, form.pos
		for _, include := range strings.Fields(attrs["data-write-include"]) {
			id, _, _ := strings.Cut(include, ":")
			if !bulkForms[id] {
				continue
			}
			_, reload := attrs["reload"]
			_, nativeReload := attrs["data-write-reload"]
			_, action := attrs["x-action"]
			if !(action && reload || !action && nativeReload) {
				report(pos, "批量写入后须刷新来源列表，逐项回执使用独立结果区")
			}
			if path := attrs["action"] + attrs[":action"]; path != "" {
				key := id + " " + path
				if bulkActions[key] {
					report(pos, "同一列表同一批量端点共用一个表单，操作值放在提交按钮上")
				}
				bulkActions[key] = true
			}

			break
		}
	}
}

func TestDrawerAndFormExamples(t *testing.T) {
	for _, tc := range []struct {
		src   string
		count int
	}{
		{`{{fill(t("ok","成功"), map("count",n))}}`, 1},
		{`{* {{fill(t("ok", "成功"), values)}} *}`, 0},
		{`<form x-action action="/save" data-write-include="list:ids" hidden></form><form id="list" data-list-bulk></form>`, 1},
		{`{{t("ok","成功",map("count",n))}}`, 0},
		{`<form id="list" data-list-bulk></form><form x-action action="/save" data-write-include="list:ids" hidden></form>`, 1},
		{`<form id="list" data-list-bulk></form><form x-action action="/save" data-write-include="list:ids" reload></form><form x-action action="/save" data-write-include="list" reload></form>`, 1},
		{`<form id="list" data-list-bulk></form><form x-action action="/save" data-write-include="list:ids" reload></form><form data-write-include="editor"></form>`, 0},
		{`<button x-drawer-trigger type="button" class='btn btn-sm' t:title="ok|确认" t="ok">确认</button>`, 2},
		{`<button x-if='n > 0' x-drawer-trigger t:title="ok|确认" t:label="ok|确认"></button>`, 1},
		{`<button type="button"></button><button x-drawer-trigger x-can="POST /save" t:title="edit|编辑" t="open">打开</button>`, 0},
		{`{{if can}}<form>{{end}}<table></table>{{if can}}</form>{{end}}`, 1},
		{`{* {{if can}}</form>{{end}} *}<form x-if="can"></form>`, 0},
	} {
		count := 0
		drawerAndFormIssues(tc.src, func(int, string) { count++ })
		if count != tc.count {
			t.Errorf("%s 检出 %d 项，预期 %d", tc.src, count, tc.count)
		}
	}
}

func TestAdminDrawerAndFormDefaults(t *testing.T) {
	if err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(data)
		drawerAndFormIssues(src, func(pos int, msg string) { t.Errorf("%s:%d %s", path, 1+strings.Count(src[:pos], "\n"), msg) })
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
