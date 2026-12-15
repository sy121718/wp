package builtin

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

func TestSharedAssetGzipImmutableETagAnd304(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	script := "console.log('runtime shared asset test');" + strings.Repeat("//padding\n", 200)
	url, err := publish.EnsureRuntimeAsset(script)
	if err != nil {
		t.Fatal(err)
	}
	r := web.New(nil)
	r.Group("/site",
		AccessGuardMiddleware("/site"),
		SiteCacheMiddleware(),
		PrecompressedAssetMiddleware("/site"),
		mw.StaticGzipMiddleware(),
	).StaticFS("/", NoDirListFS(publish.ActiveRoot()))

	req := httptest.NewRequest(http.MethodGet, "/site"+url, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态 %d，正文 %s", rec.Code, rec.Body.String())
	}
	if enc := rec.Header().Get("Content-Encoding"); enc != "gzip" {
		t.Fatalf("Content-Encoding = %q，期望 gzip", enc)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") || !strings.Contains(cc, "max-age=31536000") {
		t.Fatalf("Cache-Control = %q，期望一年 immutable", cc)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("缺少 ETag")
	}
	zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	_ = zr.Close()
	if string(plain) != script {
		t.Fatal("gzip 响应解压后不是原始运行时脚本")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/site"+url, nil)
	req2.Header.Set("Accept-Encoding", "gzip")
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("匹配 If-None-Match 应返回 304，实际 %d", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Fatalf("304 不应带正文，实际 %d 字节", rec2.Body.Len())
	}

	// 伴生压缩文件不得被直接请求。
	hidden := httptest.NewRequest(http.MethodGet, "/site"+url+".gz", nil)
	hiddenRec := httptest.NewRecorder()
	r.ServeHTTP(hiddenRec, hidden)
	if hiddenRec.Code == http.StatusOK {
		t.Fatalf("压缩伴生文件不应直接对外 200")
	}
}
