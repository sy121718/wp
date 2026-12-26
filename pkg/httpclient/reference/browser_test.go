package reference

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/httpclient"
)

func TestReferenceOfflineBrowser(t *testing.T) {
	if os.Getenv("GOWP_CHROME") == "" {
		t.Skip("指定 GOWP_CHROME 可验证实际离线浏览器")
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(204) }))
	defer server.Close()
	body := `<!doctype html><html><head><title>演示</title><link rel="stylesheet" href="/theme.css"></head>
 <body><main><div id="root"></div><script src="/bundle.js"></script>
 <button role="tab" aria-controls="size" onclick="document.querySelector('#size').hidden=false">展开型号</button>
 <section hidden id="size">隐藏型号 G173</section>
 <details><summary>材质</summary><p>316 钢</p></details>
 <button onclick="document.body.innerText='不要点击'">支付</button>
 <form action="TARGET" method="post"><button aria-expanded="false" onclick="document.body.innerText='不要点击'">提交</button></form>
 <img src="TARGET"><script src="TARGET/leak.js"></script><script src="/leak.js?secret=123"></script>
 <script>fetch("TARGET").catch(()=>{});navigator.sendBeacon("TARGET","test");window.open("TARGET");document.forms[0].submit()</script></main></body></html>`
	body = strings.ReplaceAll(body, "TARGET", server.URL)
	client := httpclient.New(httpclient.Config{MaxRedirects: -1, Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("意外身份或方法")
		}
		var typ, src string
		switch r.URL.String() {
		case "https://example.test/shop":
			typ, src = "text/html", body
		case "https://example.test/bundle.js":
			typ, src = "application/javascript", `document.getElementById("root").innerHTML="<h1>动态标题</h1>"`
		case "https://example.test/theme.css":
			typ, src = "text/css", "h1{color:rgb(12, 34, 56);font-size:36px}@media(max-width:500px){h1{font-size:23px}}"
		default:
			t.Fatalf("发起了未许可的请求 %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {typ}}, Body: io.NopCloser(strings.NewReader(src))}, nil
	})})
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	defer cancel()
	got, err := inspect(ctx, client, "https://example.test/shop", os.Getenv("GOWP_CHROME"))
	if err != nil || got.Mode != "browser" || !strings.Contains(strings.Join(got.MobileLayout, " "), "23px") || !strings.Contains(strings.Join(got.Layout, " "), "36px") || !strings.Contains(strings.Join(got.Headings, " "), "动态标题") ||
		!strings.Contains(strings.Join(got.Layout, " "), "rgb(12, 34, 56)") || !strings.Contains(strings.Join(got.Interactions, " "), "G173") ||
		!strings.Contains(strings.Join(got.Interactions, " "), "316 钢") || strings.Contains(strings.Join(got.Interactions, " "), "不要点击") || calls.Load() != 0 {
		t.Fatalf("隔离解析未通过 %+v err=%v 外联%d", got, err, calls.Load())
	}
}
func TestReferenceBrowserFallback(t *testing.T) {
	client := httpclient.New(httpclient.Config{MaxRedirects: -1, Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader("<h1>静态可用</h1>"))}, nil
	})})
	got, err := inspect(context.Background(), client, "https://example.test", "/does-not-exist/browser")
	if err != nil || got.Mode != "static" || got.Limit == "" || got.Headings[0] != "h1 静态可用" {
		t.Fatalf("无浏览器未正确降级 %+v %v", got, err)
	}
}
