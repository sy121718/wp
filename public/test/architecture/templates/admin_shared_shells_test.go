package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// 以真实宿主划分检查范围。动态 tbody 可能由脚本挂载，只有普通表头与无属性的行容器能直接复用 x-table。
func scanAdminShells(src string, report func(int, string)) {
	src = jetActions.ReplaceAllStringFunc(src, func(s string) string {
		if strings.HasPrefix(s, "{{") {
			return "JET" + strings.Repeat("\n", strings.Count(s, "\n"))
		}
		return strings.Repeat("\n", strings.Count(s, "\n"))
	})
	type shell struct {
		line, children                   int
		actions, save, table, head, body bool
	}
	var stack []shell
	z := html.NewTokenizer(strings.NewReader(src))
	for line := 1; ; {
		kind := z.Next()
		start := line
		line += strings.Count(string(z.Raw()), "\n")
		switch kind {
		case html.ErrorToken:
			return
		case html.EndTagToken:
			if len(stack) == 0 {
				continue
			}
			last := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if last.table && last.head && last.body {
				report(last.line, "x-table")
			}
			if last.actions && last.children == 1 && last.save {
				report(last.line, "x-form-actions")
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			attrs := map[string]string{}
			for _, a := range tok.Attr {
				attrs[a.Key] = a.Val
			}
			cls := strings.Fields(attrs["class"])
			has := func(name string) bool { _, ok := attrs[name]; return ok }
			uses := func(name string) bool {
				for _, c := range cls {
					if c == name {
						return true
					}
				}
				return false
			}
			node := shell{line: start}
			if len(stack) > 0 {
				parent := &stack[len(stack)-1]
				parent.children++
				if parent.table {
					if tok.Data == "thead" {
						parent.head = true
					}
					if tok.Data == "tbody" && len(attrs) == 0 {
						parent.body = true
					}
				}
				if parent.actions && tok.Data == "button" && attrs["type"] == "submit" && uses("btn-primary") && !has("name") && !has("formaction") && !has(":disabled") && !has("x-can") && !has("data-confirm") {
					parent.save = true
				}
			}
			switch tok.Data {
			case "label":
				if uses("checkbox") && uses("form-field") {
					report(start, "x-field")
				}
			case "div":
				if uses("stat-card") && uses("card") {
					report(start, "statFrame")
				}
				if uses("stat-card-inline") {
					report(start, "statInline")
				}
				if uses("tabs") && has("data-tabs") {
					report(start, "x-tabs")
				}
				node.actions = uses("form-actions")
			case "span":
				if uses("badge") && len(cls) == 2 && (strings.HasPrefix(cls[0], "badge-") || strings.HasPrefix(cls[1], "badge-")) {
					report(start, "x-badge")
				}
			case "table":
				node.table = uses("data-table") && !has("x-table")
			}
			if kind == html.StartTagToken && !voidTag.MatchString(tok.Data) {
				stack = append(stack, node)
			}
		}
	}
}

func TestAdminSharedShells(t *testing.T) {
	err := filepath.WalkDir("admin", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanAdminShells(string(data), func(line int, use string) { t.Errorf("%s:%d 请使用 %s", path, line, use) })
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestAdminSharedShellSamples(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{`<div class="form-actions"><button
 class="btn-primary btn" t="save" type="submit">提交</button></div>`, "x-form-actions"},
		{`<div class="form-actions"><button type="submit" class="btn btn-danger">删除</button></div>`, ""},
		{`<div class="form-actions"><button data-drawer-close>取消</button><button class="btn-primary" type="submit">上传</button></div>`, ""},
		{`<table class="data-table"><thead></thead><tbody id="rows"></tbody></table><table><tbody></tbody></table>`, ""},
		{`<table class="data-table wide"><thead></thead><tbody></tbody></table>`, "x-table"},
		{`<label class="form-field checkbox"><input type="checkbox"></label>`, "x-field"},
		{`<label class="checkbox"><input type="checkbox"></label>`, ""},
		{`<div data-tabs class="tabs"></div>`, "x-tabs"},
		{`<div class="stat-card card"></div>`, "statFrame"},
		{`<a class="badge badge-warning" href="/admin"></a>`, ""},
		{`<span class="badge badge-info"></span>`, "x-badge"},
		{`{* <span class="badge badge-warning"></span> *}`, ""},
	} {
		got := ""
		scanAdminShells(tc.src, func(_ int, use string) { got += use })
		if got != tc.want {
			t.Errorf("期望 %q，实际 %q，样本 %s", tc.want, got, tc.src)
		}
	}
}
