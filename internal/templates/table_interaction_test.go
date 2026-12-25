package templates

import (
	"golang.org/x/net/html"
	"strings"
	"testing"
)

func menuTreeFixture(t *testing.T) string {
	t.Helper()
	rows := []any{
		map[string]any{"ID": "m1", "Title": "站点", "Type": 1, "HasChildren": true, "Depth": 0, "Status": 1, "SortOrder": 1, "Path": "", "Remark": "", "Icon": ""},
		map[string]any{"ID": "m2", "Title": "首页", "Type": 2, "ParentID": "m1", "Depth": 1, "Hidden": true, "Status": 1, "SortOrder": 2, "Path": "/", "Remark": "", "Icon": "", "Method": "GET"},
	}
	return renderAdminEmptyProbe(t, "admin/system/menus", map[string]any{"Rows": rows, "Parents": rows[:1], "canAccess": func(path string, method ...string) bool { return path == "/api/menu/delete" }})
}

func tableAncestor(n *html.Node, tag string) *html.Node {
	for p := range n.Ancestors() {
		if p.Data == tag && p.Type == html.ElementNode {
			return p
		}
	}
	return nil
}

func tableAttr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

// 检查真实 DOM 的最近表格，避免外层或相邻表格的同名属性掩盖事件锚点丢失。
func assertTreeTable(t *testing.T, body string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for n := range doc.Descendants() {
		if _, ok := tableAttr(n, "data-tree-id"); !ok {
			continue
		}
		count++
		table := tableAncestor(n, "table")
		if table == nil {
			t.Fatal("树行未包含在表格内")
		}
		if _, ok := tableAttr(table, "data-tree-table"); !ok {
			t.Fatal("树行所属表格丢失 data-tree-table，不能绑定展开与折叠")
		}
	}
	if count == 0 {
		t.Fatal("树表样例没有树行")
	}
}

func TestMenuTreeTableBinding(t *testing.T) { assertTreeTable(t, menuTreeFixture(t)) }
