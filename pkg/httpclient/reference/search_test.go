package reference

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"go_wp/pkg/httpclient"
)

func TestSearchPublicProviders(t *testing.T) {
	var endpoints []string
	var body, kind string
	client := httpclient.New(httpclient.Config{MaxRedirects: -1, Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		endpoints = append(endpoints, r.URL.Host)
		if r.URL.Host == "zh.wikipedia.org" {
			if r.URL.Query().Get("srsearch") != "建站" {
				t.Fatal("百科收到了其他查询")
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"query":{"search":[{"title":"建站","snippet":"建设<b>站点</b>"}]}}`))}, nil
		}
		if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.URL.Query().Get("q") != "建站" {
			t.Fatal("携带额外数据")
		}
		if r.URL.Host == "custom.test" && r.URL.Query().Get("format") != "json" {
			t.Fatal("未请求 JSON")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {kind}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
	body = `{"results":[{"title":"禁止","url":"javascript:alert(1)"},{"title":"禁止","url":"https://127.0.0.1"},{"title":"<b>标题</b>","url":"https://sample.test/1","content":"说明"},{"title":"重复","url":"https://sample.test/1"}]}`
	kind = "application/json"
	result, err := search(context.Background(), client, "https://custom.test/search", "建站")
	if err != nil || result.Provider != "SearXNG" || len(result.Articles) != 1 || result.Articles[0].Title != "标题" {
		t.Fatalf("自接结果 %v %+v", err, result)
	}
	kind = "text/html"
	body = `<li class="b_algo"><h2><a href="https://sample.test/2">新<strong>标题</strong></a></h2><p>简要说明</p></li>`
	if _, err = search(context.Background(), client, "https://custom.test/search", "建站"); err == nil || len(endpoints) != 2 {
		t.Fatal("自接失败不能把词发到公开引擎")
	}
	result, err = search(context.Background(), client, "", "建站")
	if err != nil || len(result.Articles) != 1 || result.Articles[0].Title != "新标题" || result.Articles[0].Snippet != "简要说明" {
		t.Fatalf("公开检索 %v %+v", err, result)
	}
	body = "<html>blocked</html>"
	result, err = search(context.Background(), client, "", "建站")
	if err != nil || result.Provider != "Wikipedia" || !result.Degraded || len(result.Articles) != 1 || result.Articles[0].Snippet != "建设站点" {
		t.Fatalf("百科降级标识错误 %+v %v", result, err)
	}
	for _, endpoint := range []string{"https://127.1/search", "https://0x7f.0x1/search", "http://example.org", "https://user:pass@example.org", "https://example.org:8000/search", "https://example.org?q=foo", "https://127.0.0.1/search"} {
		if _, err = search(context.Background(), client, endpoint, "建站"); err == nil {
			t.Fatal("不安全端点", endpoint)
		}
	}
}
func TestSearchRealPublic(t *testing.T) {
	if os.Getenv("GOWP_TEST_PUBLIC_SEARCH") != "1" {
		t.Skip("显式允许联网后检查公开搜索")
	}
	result, err := search(context.Background(), searchClient, "", "Go programming language")
	if err != nil || result.Degraded || len(result.Articles) == 0 {
		t.Fatalf("公开检索失败 %+v %v", result, err)
	}
	t.Log(result.Provider, len(result.Articles), result.Articles[0].Source)
}
