package routers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

func TestSharedAssetEncodingOnSiteFace(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	script := strings.Repeat("console.log('预压缩运行时脚本');\n", 128)
	url, err := publish.EnsureRuntimeAsset(script)
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(publish.SharedAssetRoot(), url)
	variants := map[string][]byte{"": []byte(script)}
	for enc, suffix := range map[string]string{"br": ".br", "gzip": ".gz"} {
		data, err := os.ReadFile(base + suffix)
		if err != nil {
			t.Fatal(err)
		}
		variants[enc] = data
	}

	r := web.New(nil)
	asm := &assembly{}
	r.NoRoute(web.Chain(asm.siteFaceChain(""), func(c *web.Ctx) {
		c.AbortWithStatus(http.StatusNotFound)
	})...)
	request := func(method, path, accept, inm, byteRange string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Accept-Encoding", accept)
		req.Header.Set("If-None-Match", inm)
		req.Header.Set("Range", byteRange)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	tags := map[string]string{}
	for _, tc := range []struct{ accept, enc string }{
		{"gzip, br", "br"}, {"BR", "br"}, {"gzip", "gzip"}, {"", ""},
		{"br;q=0.3, gzip;q=0.7", "gzip"}, {"br;q=0, *", "gzip"},
		{"gzip;q=0, *", "br"}, {"br;q=bogus, gzip", "gzip"},
		{"br;q=0, gzip;q=0, *", ""}, {"*", "br"},
		{"identity, br;q=0.5, gzip;q=0.5", ""},
	} {
		t.Run(tc.accept, func(t *testing.T) {
			get := request(http.MethodGet, url, tc.accept, "", "")
			h := get.Header()
			tag := h.Get("ETag")
			if get.Code != 200 || h.Get("Content-Encoding") != tc.enc || !bytes.Equal(get.Body.Bytes(), variants[tc.enc]) {
				t.Fatalf("编码或响应体错误：%d %v，正文 %d 字节", get.Code, h, get.Body.Len())
			}
			if tag == "" || !strings.Contains(h.Get("Vary"), "Accept-Encoding") || !strings.Contains(h.Get("Cache-Control"), "max-age=31536000, immutable") {
				t.Fatalf("缓存响应头错误：%v", h)
			}
			for enc, other := range tags {
				if (enc == tc.enc) != (tag == other) {
					t.Fatalf("编码 %q / %q 的 ETag 错误：%s / %s", enc, tc.enc, other, tag)
				}
			}
			tags[tc.enc] = tag
			head := request(http.MethodHead, url, tc.accept, "", "")
			if head.Code != 200 || head.Header().Get("ETag") != tag || head.Header().Get("Content-Encoding") != tc.enc || head.Header().Get("Content-Length") != strconv.Itoa(len(variants[tc.enc])) || head.Body.Len() != 0 {
				t.Fatalf("HEAD 不能与 GET 的编码信息分叉：%d %v", head.Code, head.Header())
			}
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				hit := request(method, url, tc.accept, tag, "")
				if hit.Code != 304 || hit.Body.Len() != 0 || hit.Header().Get("ETag") != tag || !strings.Contains(hit.Header().Get("Vary"), "Accept-Encoding") {
					t.Fatalf("%s 条件请求错误：%d %v", method, hit.Code, hit.Header())
				}
			}
		})
	}
	if t.Failed() {
		return
	}
	ranged := request(http.MethodGet, url, "br, gzip", tags["br"], "bytes=0-9")
	if ranged.Code != 206 || ranged.Header().Get("Content-Encoding") != "" || ranged.Header().Get("ETag") != tags[""] || ranged.Body.String() != script[:10] {
		t.Fatalf("Range 未使用明文：%d %v", ranged.Code, ranged.Header())
	}
	for _, suffix := range []string{".br", ".gz"} {
		if rec := request(http.MethodGet, url+suffix, "gzip, br", "", ""); rec.Code != 404 {
			t.Fatalf("直接访问 %s 得到 %d", suffix, rec.Code)
		}
	}
	if err := os.Remove(base + ".br"); err != nil {
		t.Fatal(err)
	}
	fallback := request(http.MethodGet, url, "br, gzip", tags["br"], "")
	if fallback.Code != 200 || fallback.Header().Get("ETag") != tags["gzip"] || fallback.Header().Get("Content-Encoding") != "gzip" || !bytes.Equal(fallback.Body.Bytes(), variants["gzip"]) {
		t.Fatalf("缺少 br 应回退 gzip：%d %v", fallback.Code, fallback.Header())
	}
	if err := os.Remove(base + ".gz"); err != nil {
		t.Fatal(err)
	}
	live := request(http.MethodGet, url, "br, gzip", tags[""], "")
	if live.Code != 200 || live.Header().Get("ETag") == tags[""] || live.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("实时 gzip 不得命中明文 ETag：%d %v", live.Code, live.Header())
	}
}
