package reference

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"go_wp/pkg/httpclient"
)

func tinyPNG(t *testing.T, pixel color.RGBA, h int) []byte {
	t.Helper()
	raw := image.NewRGBA(image.Rect(0, 0, 1, h))
	for i := range h {
		raw.SetRGBA(0, i, pixel)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, raw); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func mhtmlFixture(t *testing.T, page string) []byte {
	t.Helper()
	var b bytes.Buffer
	fmt.Fprintf(&b, "Snapshot-Content-Location: %s\r\nContent-Type: multipart/related; boundary=snapshot\r\n\r\n", page)
	part := func(mime, loc, data string) {
		fmt.Fprintf(&b, "--snapshot\r\nContent-Type: %s\r\nContent-Location: %s\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n", mime, loc, base64.StdEncoding.EncodeToString([]byte(data)))
	}
	part("text/html", page, `<html><head><link rel="stylesheet" href="/s/main.css?ver=1.2"><link rel="stylesheet" href="cid:extra"></head>
 <body><form><input type=password value="secret"></form><script>fetch('secret')</script><section onclick="secret"><h1>作品</h1><picture><source media="(max-width: 767px)" srcset="/mobile.png"><img src="/a.jpg"></picture></section></body></html>`)
	part("text/css", "https://example.org/s/main.css?ver=1.2", `h1{color: #112233}section{background-image:url('../桌面.png')}a{background:url(https://evil.test/external.png)}`)
	part("text/css", "cid:extra", `h1{font-size:46px}`)
	img := string(tinyPNG(t, color.RGBA{R: 255, A: 255}, 1))
	part("image/png", "https://example.org/"+url.PathEscape("桌面")+".png", img)
	part("image/png", "https://example.org/mobile.png", img)
	part("image/png", "https://evil.test/external.png", img)
	part("image/png", "https://example.org/fake.png", "<svg onload='secret'/>")
	b.WriteString("--snapshot--\r\n")
	return b.Bytes()
}

func TestCaptureArchive(t *testing.T) {
	const link = "https://example.org/items/"
	base, e := captureBase(link)
	if e != nil {
		t.Fatal(e)
	}
	body := mhtmlFixture(t, link)
	a, e := openArchive(base, body)
	if e != nil {
		t.Fatal(e)
	}
	src, _, e := a.document(context.Background(), nil, "")
	if e != nil || len(a.images) != 2 || len(a.styles) != 2 || !strings.Contains(src, "font-size:46px") || !strings.Contains(src, "color: #112233") || !strings.Contains(src, "data:image/png;base64,iVBOR") || !strings.Contains(src, "srcset=") || !strings.Contains(src, "script-src &#39;none&#39;") {
		t.Fatalf("离线复原异常 %v %s", e, src)
	}
	for _, deny := range []string{"secret", "<script", "evil.test", "<input", "onclick", "<form"} {
		if strings.Contains(src, deny) {
			t.Errorf("重放文档中仍有 %q", deny)
		}
	}
	if _, e := CapturePair(context.Background(), link, body, mhtmlFixture(t, "https://example.org/another")); e == nil {
		t.Fatal("不允许两份归档路径不一致")
	}
	if _, e := CapturePair(context.Background(), link, body, make([]byte, snapshotLimit)); e == nil {
		t.Fatal("归档合计超出限额")
	}
	if _, e := Capture(context.Background(), link, []byte("<main>Authorization: Bearer secret</main>")); e == nil {
		t.Fatal("页面含凭据时不能重放")
	}
}

func TestCaptureAssetWhitelist(t *testing.T) {
	var mutex sync.Mutex
	var calls []string
	client := httpclient.New(httpclient.Config{MaxRedirects: -1, Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		mutex.Lock()
		calls = append(calls, r.URL.String())
		mutex.Unlock()
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Method != "GET" {
			t.Error("资源请求包含身份或写入方法")
		}
		var src, typ string
		switch r.URL.String() {
		case "https://example.org/theme/base.css?ver=12.3":
			typ, src = "text/css", `/* url(forge.jpg) */ section{background:url("../封面.png")}h1{background:url(//127.0.0.1/a.jpg)}div{background:url(data:image/svg+xml,test)}a{background:image-set("data:image/svg+xml,secret")}`
		case "https://example.org/" + url.PathEscape("封面") + ".png":
			typ = "image/png"
			src = string(tinyPNG(t, color.RGBA{B: 255, A: 255}, 1))
		default:
			t.Errorf("不应读取 %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {typ}}, Body: io.NopCloser(strings.NewReader(src))}, nil
	})})
	base, e := captureBase("https://example.org/")
	if e != nil {
		t.Fatal(e)
	}
	a, e := openArchive(base, []byte(`<link rel=stylesheet href="/theme/base.css?ver=12.3"><link rel=stylesheet href="/secret.css?token=x"><link rel=stylesheet href="https://user:pw@example.org/a.css"><img src="https://example.org:8080/x.png"><img src="/img.svg"><img src="//example.com/a.png"><section>品牌</section>`))
	if e != nil {
		t.Fatal(e)
	}
	src, _, e := a.document(context.Background(), client, "")
	if e != nil || len(calls) != 2 || len(a.images) != 1 || strings.Contains(src, "data:image/svg") {
		t.Fatalf("资源过滤失败 %v %v %s", calls, e, src)
	}
}

func TestCaptureDifference(t *testing.T) {
	view := func(v uint8, h int) Viewport {
		return Viewport{Width: 1, Height: h, CapturedHeight: h, PNG: tinyPNG(t, color.RGBA{R: v, G: v, B: v, A: 255}, h)}
	}
	d, e := difference(context.Background(), view(0, 1), view(0, 2))
	if e != nil || d.ChangedPct != 50 || d.MeanError != 50 {
		t.Fatalf("未计算缺失行 %+v %v", d, e)
	}
	d, e = difference(context.Background(), view(0, 1), view(255, 1))
	if e != nil || d.ChangedPct != 100 || d.MeanError != 100 {
		t.Fatalf("黑白差分异常 %v %v", d, e)
	}
	d, e = difference(context.Background(), view(12, 1), view(0, 1))
	if e != nil || d.ChangedPct != 0 || d.MeanError <= 0 {
		t.Fatal("阈值不应影响逐通道均值")
	}
}
