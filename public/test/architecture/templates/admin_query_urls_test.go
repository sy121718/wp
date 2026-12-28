package templates

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

// 限定在查询串边界，避免把字段名、DOM ID 和普通文案格式化误判为地址。
var manualQueryURL = regexp.MustCompile(`\bsprintf\s*\(\s*["'](?:/[^"'?]*|%s)?\?[^"']*%[svdq]|["'](?:/[^"'?]*\?|[?&])(?:[\w.%-]+=[^"'\s&]*&)*[\w.%-]*=?["']\s*\+|(?:href|action|src|data-[\w-]+)\s*=\s*["']/[^"'?\s]*\?[^"'\s]*\{\{`)

func TestAdminQueryURLExamples(t *testing.T) {
	for _, s := range []string{`sprintf("/admin/a?q=%s", q)`, `sprintf("/admin/a?%s", .ListQuery)`, `"/admin/b?id=" + v`, `base + "&kind=" + k`, `<a href="/admin/p?x={{id}}">`} {
		if !manualQueryURL.MatchString(s) {
			t.Errorf("漏检 %s", s)
		}
	}
	for _, s := range []string{`sprintf("rows[%s].id", id)`, `sprintf("总计 %s", n)`, `queryURL("/admin/a", "q", .Q)`, `withQuery("/a", .ListQuery)`, `<input name="rows[]" value="{{id}}">`, `<a href="/admin/b?id=1">`} {
		if manualQueryURL.MatchString(s) {
			t.Errorf("误报 %s", s)
		}
	}
}

func TestAdminQueryURLs(t *testing.T) {
	for _, root := range []string{"admin", "workbench", "../../pkg/view/ui/templates/admin"} {
		files := os.DirFS(root)
		err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".html") {
				return err
			}
			raw, err := fs.ReadFile(files, name)
			if err != nil {
				return err
			}
			src := uiComments.ReplaceAllStringFunc(string(raw), func(s string) string { return strings.Repeat("\n", strings.Count(s, "\n")) })
			for _, loc := range manualQueryURL.FindAllStringIndex(src, -1) {
				t.Errorf("%s/%s:%d 请用 queryURL 或 withQuery 传递查询参数，发现 %s", root, name, 1+strings.Count(src[:loc[0]], "\n"), src[loc[0]:loc[1]])
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
