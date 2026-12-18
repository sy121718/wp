package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/pagination"
)

// safeURL 的放行 / 拦截判定逐条覆盖：
// 前 6 条是同源或明确白名单形状（必须原样返回），后 6 条是协议注入与外站跳转
// （必须降级成 "#"）。判定用白名单，所以这里也按「允许什么」组织用例。
func TestSafeURLJudge(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"https 绝对地址", "https://a/b", "https://a/b"},
		{"站内绝对路径", "/admin/x", "/admin/x"},
		{"站内相对路径", "./x", "./x"},
		{"锚点", "#top", "#top"},
		{"纯查询串", "?page=2", "?page=2"},
		{"空串", "", ""},
		{"大小写混写的 javascript", "JaVaScRiPt:alert(1)", "#"},
		{"前导空格的 javascript", " javascript:alert(1)", "#"},
		{"data 协议", "data:text/html,x", "#"},
		{"协议相对外站", "//evil.com", "#"},
		{"未知 scheme 降级", "ftp://x", "#"},
		{"vbscript 协议", "vbscript:x", "#"},
		// 浏览器在 http(s) 上下文里把反斜杠当正斜杠，所以这两种写法都是
		// `//evil.com` 的协议相对外跳，纯文本匹配 `//` 前缀拦不住。
		{"反斜杠伪装的协议相对外站", `/\evil.com`, "#"},
		{"双反斜杠外站", `\\evil.com`, "#"},
		// 站内路径里的反斜杠归一成 `/` 后放行：判断与返回必须是同一个形态，
		// 否则浏览器仍会按归一后的地址跳转，白名单形同虚设。
		{"站内路径反斜杠归一", `/path\to`, "/path/to"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := safeURL(tc.in); got != tc.want {
				t.Fatalf("safeURL(%q) = %q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

// 控制字符变形（黑名单绕过的经典载荷）必须同样被拦：浏览器解析前会剥掉这些字符。
func TestSafeURLStripsControlCharsBeforeJudging(t *testing.T) {
	for _, in := range []string{
		"\tjavascript:alert(1)",
		"java\tscript:alert(1)",
		"java\nscript:alert(1)",
		"\x00javascript:alert(1)",
		" javascript:alert(1)\x7f",
	} {
		if got := safeURL(in); got != "#" {
			t.Fatalf("safeURL(%q) = %q，期望 %q", in, got, "#")
		}
	}
}

// 接入点：模板全局函数本身可用，且 queryURL / pageBase 的返回值已过白名单。
func TestSafeURLWiring(t *testing.T) {
	if out := executeShortTag(t, shortTagSet(t, `{{safeURL("javascript:alert(1)")}}`), nil); out != "#" {
		t.Fatalf("模板 safeURL 全局函数产物不符：%q", out)
	}
	if got := queryURL("javascript:alert(1)", "page", 2); got != "#" {
		t.Fatalf("queryURL 未拦截危险协议：%q", got)
	}
	if got := queryURL("/admin/x", "page", 2); got != "/admin/x?page=2" {
		t.Fatalf("queryURL 误伤站内路径：%q", got)
	}
	// PageBase 会先 url.Parse：javascript: 的 opaque 部分不进 Path，结果已是空串；
	// 这条断言固定「不把危险 scheme 拼回来」的出口行为。
	if got := pageBase("javascript:alert(1)"); got == "javascript:alert(1)" {
		t.Fatalf("pageBase 未降级危险协议：%q", got)
	}
}

// 接入点：createdLink 的 href 走 safeURL，危险协议落成 "#"；
// pagerBar 的 reqPath 同样走 safeURL，分页产物里不能出现危险 scheme。
func TestSafeURLWiringPartialShortTags(t *testing.T) {
	out := executeShortTag(t, shortTagSet(t,
		`{{createdLink("x", "javascript:alert(1)", "打开")}}`), nil)
	if !strings.Contains(out, `href="#"`) || strings.Contains(out, "javascript:") {
		t.Fatalf("createdLink 未拦截危险协议：%q", out)
	}

	page := pagination.Page{Total: 120, Page: 5, Limit: 20}
	out = executeShortTag(t, shortTagSet(t, `{{pagerBar(.Pagination, .["req_path"])}}`), map[string]any{
		"Pagination": page,
		"req_path":   "javascript:alert(1)",
	})
	if strings.Contains(out, "javascript:") {
		t.Fatalf("pagerBar 未拦截危险协议：%q", out)
	}
}

// 接入点：emptyState 的 actionHref 同样由 Go 搬进 <a href>，不收口就是同一个注入面。
func TestSafeURLWiringEmptyState(t *testing.T) {
	out := executeShortTag(t, shortTagSet(t,
		`{{emptyState("暂无数据", "javascript:alert(1)", "去新建")}}`), nil)
	if strings.Contains(out, "javascript:") {
		t.Fatalf("emptyState 未拦截危险协议：%q", out)
	}
	out = executeShortTag(t, shortTagSet(t,
		`{{emptyState("暂无数据", "/admin/x", "去新建")}}`), nil)
	if !strings.Contains(out, `href="/admin/x"`) {
		t.Fatalf("emptyState 误伤站内路径：%q", out)
	}
}

func TestSafeURLWholeValueRendering(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		data         map[string]any
		want         string
	}{
		{"查询串实体只转义一次", `<a href="{{ safeURL(sprintf("/x?id=%s&name=%s", .ID, .Name)) }}">x</a>`, map[string]any{"ID": "1", "Name": `a"&b`}, `<a href="/x?id=1&amp;name=a&#34;&amp;b">x</a>`},
		{"危险协议降级", `<a href="{{ safeURL(.URL) }}">x</a>`, map[string]any{"URL": "javascript:alert(1)"}, `<a href="#">x</a>`},
		{"条件选择完整值", `<a href="{{ safeURL(.Show ? .URL : "#") }}">x</a>`, map[string]any{"Show": false, "URL": "https://example.com"}, `<a href="#">x</a>`},
		{"管道保持普通URL", `<img src="{{ .URL | safeURL }}">`, map[string]any{"URL": "https://example.com/image?q=1&v=2"}, `<img src="https://example.com/image?q=1&amp;v=2">`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := executeShortTag(t, shortTagSet(t, tc.source), tc.data)
			if got != tc.want {
				t.Fatalf("渲染字节不符：got=%q want=%q", got, tc.want)
			}
		})
	}
}

func TestSafeImgSrc(t *testing.T) {
	pngDataURL := "data:image/png;base64,iVBORw0KGgo="
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"光栅 png base64 放行", pngDataURL, pngDataURL},
		{"大写 scheme 归一放行", "Data:Image/PNG;base64,iVBORw0KGgo=", pngDataURL},
		{"控制字符剥离后光栅图放行", "data:image/jpeg;base64,\tABCD1234==", "data:image/jpeg;base64,ABCD1234=="},
		{"站内相对路径放行", "/static/img/logo.png", "/static/img/logo.png"},
		{"https 地址放行", "https://example.com/a.webp", "https://example.com/a.webp"},
		{"拒绝 SVG data URL", "data:image/svg+xml;base64,PHN2Zz4=", ""},
		{"拒绝 HTML data URL", "data:text/html,<script>alert(1)</script>", ""},
		{"拒绝非 base64 data 图片", "data:image/png,rawbytes", ""},
		{"拒绝 payload 带非法字符", "data:image/png;base64,abc!def", ""},
		{"拒绝 javascript 协议", "javascript:alert(1)", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := safeImgSrc(tc.in); got != tc.want {
				t.Fatalf("safeImgSrc(%q) = %q，期望 %q", tc.in, got, tc.want)
			}
		})
	}

	out := executeShortTag(t, shortTagSet(t, `<img src="{{ safeImgSrc(.Src) }}">`), map[string]any{"Src": pngDataURL})
	want := `<img src="` + pngDataURL + `">`
	if out != want {
		t.Fatalf("模板 safeImgSrc 渲染不符：got=%q want=%q", out, want)
	}
}
