package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"go_wp/pkg/web"
)

func TestStaticCacheGzipImmutableETagAnd304(t *testing.T) {
	assets := fstest.MapFS{
		"css/theme.min.css":    {Data: []byte("body{color:red}" + strings.Repeat("\n.x{}", 300))},
		"css/theme.min.css.gz": {Data: gzipBytes(t, "body{color:red}"+strings.Repeat("\n.x{}", 300))},
	}
	r := web.New(nil)
	r.Group("/static",
		StaticCacheMiddleware(assets),
		PrecompressedStaticMiddleware(assets),
		StaticGzipMiddleware(),
	).StaticFS("/", http.FS(assets))

	req := httptest.NewRequest(http.MethodGet, "/static/css/theme.min.css?v=abc123", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态 %d: %s", rec.Code, rec.Body.String())
	}
	if enc := rec.Header().Get("Content-Encoding"); enc != "gzip" {
		t.Fatalf("Content-Encoding = %q，期望 gzip", enc)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") || !strings.Contains(cc, "max-age=31536000") {
		t.Fatalf("Cache-Control = %q，期望 immutable", cc)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("缺少 ETag")
	}
	if rec.Body.Len() < 2 || rec.Body.Bytes()[0] != 0x1f || rec.Body.Bytes()[1] != 0x8b {
		t.Fatal("响应体不是 gzip 字节流")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/static/css/theme.min.css?v=abc123", nil)
	req2.Header.Set("Accept-Encoding", "gzip")
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("匹配 If-None-Match 应 304，实际 %d", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Fatalf("304 不应带正文，实际 %d 字节", rec2.Body.Len())
	}

	// 未带版本查询串：不缓存为 immutable。
	req3 := httptest.NewRequest(http.MethodGet, "/static/css/theme.min.css", nil)
	rec3 := httptest.NewRecorder()
	r.ServeHTTP(rec3, req3)
	if cc := rec3.Header().Get("Cache-Control"); strings.Contains(cc, "immutable") {
		t.Fatalf("无版本查询串不应 immutable: %q", cc)
	}
}

var _ = bytes.MinRead
