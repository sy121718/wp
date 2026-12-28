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

var splitFormEnd = regexp.MustCompile(`\{\{-?\s*if\s+[^{}]+?\}\}\s*</form\s*>`)

// 只约束可从公共抽屉直接得到的默认值。独立标题、附加权限和自定义正文仍由模板声明。
func drawerAndFormIssues(src string, report func(int, string)) {
	masked := []byte(src)
	for _, loc := range jetActions.FindAllStringIndex(src, -1) {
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
			masked[i] = '_'
		}
	}
	z := html.NewTokenizer(strings.NewReader(string(masked)))
	for offset := 0; ; {
		kind := z.Next()
		if kind == html.ErrorToken {
			return
		}
		pos := offset
		offset += len(z.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		if token.Data != "button" {
			continue
		}
		attrs := map[string]string{}
		for _, attr := range token.Attr {
			attrs[attr.Key] = attr.Val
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
}

func TestDrawerAndFormExamples(t *testing.T) {
	for _, tc := range []struct {
		src   string
		count int
	}{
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
