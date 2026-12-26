// Package htmltest 按浏览器解析后的元素验证服务端渲染结果。
package htmltest

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// PostForm 要求恰有一个向指定地址提交的 POST 表单，返回该表单供测试继续核对字段和权限。
func PostForm(t testing.TB, body, action string) string {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var found *html.Node
	for n := range doc.Descendants() {
		if n.DataAtom != atom.Form {
			continue
		}
		var method, target string
		for _, a := range n.Attr {
			switch a.Key {
			case "method":
				method = a.Val
			case "action":
				target = a.Val
			}
		}
		if !strings.EqualFold(method, "post") || target != action {
			continue
		}
		if found != nil {
			t.Fatalf("POST %s 存在重复表单", action)
		}
		found = n
	}
	if found == nil {
		t.Fatalf("缺少 POST %s 表单", action)
	}
	var out strings.Builder
	if err := html.Render(&out, found); err != nil {
		t.Fatal(err)
	}
	return out.String()
}
