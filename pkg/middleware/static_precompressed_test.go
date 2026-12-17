package middleware

import (
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go_wp/pkg/web"
)

// runStaticPrecompressed 跑一次 /static 请求，并报告预压缩未命中时是否落到原文件出口。
func runStaticPrecompressed(t *testing.T, assets fstest.MapFS, target, method string, headers map[string]string) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	router := web.New(nil)
	router.Use(PrecompressedStaticMiddleware(assets))
	fellThrough := false
	router.GET("/static/*filepath", func(c *web.Ctx) {
		fellThrough = true
		c.String(http.StatusOK, "plain")
	})
	req := httptest.NewRequest(method, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec, fellThrough
}

func gzipBytes(t *testing.T, s string) []byte {
	t.Helper()
	var buf strings.Builder
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return []byte(buf.String())
}

func TestPrecompressedStaticServesGzipWhenAccepted(t *testing.T) {
	assets := fstest.MapFS{
		"css/ui.css":    {Data: []byte("plain-css")},
		"css/ui.css.gz": {Data: gzipBytes(t, "plain-css")},
	}
	rec, fellThrough := runStaticPrecompressed(t, assets, "/static/css/ui.css", http.MethodGet,
		map[string]string{"Accept-Encoding": "gzip, deflate"})
	if fellThrough {
		t.Error("命中预压缩后不应再走原文件出口")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("状态 %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Errorf("Content-Encoding = %q，期望 gzip", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Errorf("Content-Type = %q，应按原始文件推断", got)
	}
	if rec.Header().Get("Vary") != "Accept-Encoding" {
		t.Errorf("缺少 Vary: Accept-Encoding，缓存会把 gzip 版本发给不支持它的客户端")
	}
	if rec.Body.Len() != 0 && !strings.HasPrefix(rec.Body.String(), "\x1f\x8b") {
		t.Error("响应体不是 gzip 字节流")
	}
}

func TestPrecompressedStaticFallsThrough(t *testing.T) {
	assets := fstest.MapFS{
		"css/ui.css": {Data: []byte("plain-css")},
	}
	cases := []struct {
		name    string
		target  string
		headers map[string]string
	}{
		{"客户端不接受 gzip", "/static/css/ui.css", map[string]string{"Accept-Encoding": "identity"}},
		{"没有预压缩文件", "/static/css/ui.css", map[string]string{"Accept-Encoding": "gzip"}},
		{"Range 请求", "/static/css/ui.css", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-3"}},
		{"越界路径", "/static/../secret", map[string]string{"Accept-Encoding": "gzip"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, fellThrough := runStaticPrecompressed(t, assets, c.target, http.MethodGet, c.headers)
			if !fellThrough {
				t.Error("未命中时必须放行给后续中间件，不能自己结束请求")
			}
		})
	}
}

func TestPrecompressedStaticHeadHasNoBody(t *testing.T) {
	assets := fstest.MapFS{
		"js/a.js":    {Data: []byte("x")},
		"js/a.js.gz": {Data: gzipBytes(t, "x")},
	}
	rec, fellThrough := runStaticPrecompressed(t, assets, "/static/js/a.js", http.MethodHead,
		map[string]string{"Accept-Encoding": "gzip"})
	if fellThrough {
		t.Error("HEAD 命中预压缩时应由中间件回答")
	}
	if rec.Body.Len() != 0 {
		t.Errorf("HEAD 不应有响应体，实际 %d 字节", rec.Body.Len())
	}
}

func TestPrecompressedStaticCachesGzipBytes(t *testing.T) {
	gz1 := gzipBytes(t, "plain-css")
	mod := time.Unix(1700000000, 0)
	assets := fstest.MapFS{
		"css/ui.css":    {Data: []byte("plain-css"), ModTime: mod},
		"css/ui.css.gz": {Data: gz1, ModTime: mod},
	}
	counted := newCountingOpenFS(assets)
	router := web.New(nil)
	router.Use(PrecompressedStaticMiddleware(counted))
	fellThrough := false
	router.GET("/static/*filepath", func(c *web.Ctx) {
		fellThrough = true
		c.String(http.StatusOK, "plain")
	})
	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/static/css/ui.css", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	rec1 := request()
	if fellThrough || rec1.Body.String() != string(gz1) {
		t.Fatalf("首次应命中预压缩，fellThrough=%v body=%q", fellThrough, rec1.Body.String())
	}
	if got := counted.openCount("css/ui.css.gz"); got != 1 {
		t.Fatalf("首次应读取 .gz 一次，实际 %d", got)
	}

	rec2 := request()
	if fellThrough || rec2.Body.String() != string(gz1) {
		t.Fatalf("二次应命中缓存，fellThrough=%v", fellThrough)
	}
	if got := counted.openCount("css/ui.css.gz"); got != 1 {
		t.Fatalf("二次请求不应重复 ReadFile(.gz)，实际 %d", got)
	}

	gz2 := gzipBytes(t, "plain-css-v2-longer")
	assets["css/ui.css.gz"] = &fstest.MapFile{Data: gz2, ModTime: mod.Add(time.Minute)}
	rec3 := request()
	if fellThrough || rec3.Body.String() != string(gz2) {
		t.Fatalf("文件变化后应返回新的 .gz 字节，fellThrough=%v", fellThrough)
	}
	if got := counted.openCount("css/ui.css.gz"); got != 2 {
		t.Fatalf("文件变化后应重新读取 .gz，实际 %d", got)
	}
}
