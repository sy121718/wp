package mailservice

import (
	"strings"
	"testing"
)

func TestSanitizeRawHTML(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"script", `<p>ok</p><script>alert(1)</script>`},
		{"style", `<style>body{color:red}</style><p>x</p>`},
		{"iframe", `<iframe src="https://evil"></iframe>`},
		{"事件属性", `<img src="x" onerror="alert(1)">`},
		{"javascript协议", `<a href="javascript:alert(1)">点我</a>`},
		{"js协议单引号", `<a href='javascript:alert(1)'>点我</a>`},
		// 正则黑名单绕过的典型写法：必须由 AST 白名单拦截。
		{"无引号斜杠分隔属性", `<img/src=x/onerror=alert(1)>`},
		{"实体编码协议", `<a href="&#106;avascript:alert(1)">点我</a>`},
		{"data html", `<a href="data:text/html;base64,PHNjcmlwdD4=">x</a>`},
		{"制表符切分协议", "<a href=\"java\tscript:alert(1)\">x</a>"},
		{"条件注释脚本", `<!--[if IE]><script>alert(1)</script><![endif]--><p>ok</p>`},
		{"样式内联表达式", `<p style="background:url(javascript:alert(1))">x</p>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := SanitizeRawHTML(c.in)
			low := strings.ToLower(out)
			// onerror 只按「真实属性」判定：解析器把 onerror 吞进 src 值时它只是文本，不是事件处理器。
			for _, bad := range []string{"<script", " onerror=", "onerror=\"", "<iframe", "<style", "javascript:", "data:text/html", "expression("} {
				if strings.Contains(low, bad) {
					t.Fatalf("净化后仍含 %q：%s", bad, out)
				}
			}
		})
	}
	// data:image 图片允许保留（邮件签名/内联图）。
	if out := SanitizeRawHTML(`<img src="data:image/png;base64,iVBORw0KGgo=">`); !strings.Contains(out, "data:image/png") {
		t.Fatalf("data:image 图片应保留：%s", out)
	}
	// 正常排版结构保留（表格/样式/链接）。
	keep := `<table><tr><td style="color:red"><a href="https://shop.example.com">去逛逛</a></td></tr></table>`
	out := SanitizeRawHTML(keep)
	for _, want := range []string{"<table>", "<td", "color:red", `href="https://shop.example.com"`, "去逛逛"} {
		if !strings.Contains(out, want) {
			t.Fatalf("排版结构应保留 %q：%s", want, out)
		}
	}
	// 正常内容保留。
	if out := SanitizeRawHTML(`<p style="color:red">保留</p>`); !strings.Contains(out, "保留") {
		t.Fatalf("正常内容应保留：%s", out)
	}
}

// TestSanitizeVoidTagsAndDataURI void 标签不写闭合标签；data: 只对 src 放行静态位图。
func TestSanitizeVoidTagsAndDataURI(t *testing.T) {
	out := SanitizeRawHTML(`<p>a<br>b<hr><img src="https://x/y.png" alt=""></p>`)
	for _, bad := range []string{"</br>", "</hr>", "</img>"} {
		if strings.Contains(out, bad) {
			t.Fatalf("void 标签不应写闭合标签 %q：%s", bad, out)
		}
	}
	for _, want := range []string{"<br>", "<hr>", "<img "} {
		if !strings.Contains(out, want) {
			t.Fatalf("void 标签应保留 %q：%s", want, out)
		}
	}
	// svg+xml data URI 在 src 上也要拦下（SVG 可带脚本）。
	if out := SanitizeRawHTML(`<img src="data:image/svg+xml;base64,PHN2Zz4=">`); strings.Contains(strings.ToLower(out), "svg+xml") {
		t.Fatalf("data:image/svg+xml 不应保留：%s", out)
	}
	// data: 在 href 上整体禁止。
	if out := SanitizeRawHTML(`<a href="data:image/png;base64,AAAA">x</a>`); strings.Contains(strings.ToLower(out), "data:image") {
		t.Fatalf("href 不应放行 data:：%s", out)
	}
	// 静态位图在 src 上保留。
	if out := SanitizeRawHTML(`<img src="data:image/webp;base64,AAAA">`); !strings.Contains(out, "data:image/webp") {
		t.Fatalf("src 上的静态位图 data URI 应保留：%s", out)
	}
}
