package reference

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"go_wp/pkg/httpclient"
	"go_wp/pkg/httpclient/ssrf"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestPageReferenceGuards(t *testing.T) {
	calls := 0
	page := `<!doctype html><html><head><title>示例</title><meta name="description" content="示例内容"></head><body>
    <header><nav><a href="/secret">隐藏的地址</a></nav></header>
    <main><section><h1>首页 <em>标题</em></h1>
    <script>fetch('https://other.test')</script><template><button>忽略</button></template>
    <h2 hidden>不展示</h2><h2>详情</h2><button>立即购买</button><a role="button" href="/order">下单</a>
    <div aria-hidden="true"><button>禁用</button></div></section></main></body></html>`
	code := 200
	typ := "text/html; charset=utf-8"
	client := httpclient.New(httpclient.Config{MaxBodyBytes: 1024, MaxRedirects: -1, Retry: httpclient.RetryPolicy{MaxAttempts: 1},
		Transport: fixtureTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			if req.Method != "GET" || req.URL.String() != "https://example.test/catalog" || req.Header.Get("Authorization") != "" ||
				req.Header.Get("Cookie") != "" || req.Header.Get("Referer") != "" || req.Body != nil {
				t.Fatal("参考页请求携带额外数据")
			}
			return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {typ}, "Location": {"https://example.test/other"}}, Body: io.NopCloser(strings.NewReader(page))}, nil
		})})
	for _, url := range []string{"http://example.test", "https://user:pass@example.test", "https://example.test?token=private", "https://example.test:8443/", "https://example.test/#secret", "file:///tmp/demo", "https://example.test/" + strings.Repeat("a", 2048)} {
		if _, err := fetchPage(context.Background(), client, url); err == nil {
			t.Errorf("错误接受 %s", url)
		}
	}
	if calls != 0 {
		t.Fatal("无效链接触发网络请求")
	}
	const target = "https://example.test/catalog"
	out, err := fetchPage(context.Background(), client, target)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || out.Title != "示例" || out.Description != "示例内容" ||
		!slices.Equal(out.Sections, []string{"header", "nav", "main", "section"}) ||
		!slices.Equal(out.Headings, []string{"h1 首页 标题", "h2 详情"}) ||
		!slices.Equal(out.Actions, []string{"立即购买", "下单"}) {
		t.Fatalf("提取内容异常 %+v", out)
	}
	code = 302
	if _, err := fetchPage(context.Background(), client, target); err == nil || calls != 2 {
		t.Fatal("重定向错误地获准")
	}
	code = 200
	typ = "application/octet-stream"
	if _, err := fetchPage(context.Background(), client, target); err == nil {
		t.Fatal("错误接受非 HTML")
	}
	typ = "text/html"
	page += strings.Repeat("x", 1025)
	if _, err := fetchPage(context.Background(), client, target); !errors.Is(err, httpclient.ErrBodyTooLarge) {
		t.Fatalf("响应上限错误 %v", err)
	}
	for _, url := range []string{"https://127.0.0.1/", "https://10.1.1.1/", "https://[::1]/"} {
		if _, err := Page(context.Background(), url); !errors.Is(err, ssrf.ErrForbidden) {
			t.Fatalf("没有拒绝内部地址 %s：%v", url, err)
		}
	}
}

func TestPageReferenceOutlineLimits(t *testing.T) {
	input := strings.Repeat("<section><h1>"+strings.Repeat("甲", 120)+"</h1><button>按钮</button></section>", 50)
	out, err := parseOutline(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Sections) != 40 || len(out.Headings) != 24 || len(out.Actions) != 12 || utf8.RuneCountInString(out.Headings[0]) != 99 {
		t.Fatalf("未限制输出 %+v", out)
	}
	if _, err := parseOutline(strings.NewReader("<script>document.write('内容')</script>")); err == nil {
		t.Fatal("脚本页未拒绝")
	}
}
