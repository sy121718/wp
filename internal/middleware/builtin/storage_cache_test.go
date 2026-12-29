package builtin

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"go_wp/pkg/web"
)

const (
	okImmutable  = "public, max-age=31536000, immutable"
	okRevalidate = "public, max-age=0, must-revalidate"
)

func newCacheProbeRouter(t *testing.T, root string) *web.Router {
	t.Helper()
	router := web.New(nil)
	g := router.Group("/storage",
		func(c *web.Ctx) {
			c.SetHeader("X-Content-Type-Options", "nosniff")
			c.Next()
		},
		StorageCacheMiddleware(),
	)
	g.StaticFS("/", NoDirListFS(root))
	return router
}

func TestStorageTimingOnlyForInlineImages(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"hero.png", "hero_full-1-1234abcd.jpg", "attachment.jpg", "unknown.jpg", "clip.mp4", "doc.pdf", "font.woff2"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("asset"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	router := web.New(nil)
	router.Group("/storage", func(c *web.Ctx) {
		switch c.Request().URL.Path {
		case "/storage/attachment.jpg", "/storage/doc.pdf":
			c.SetHeader("Content-Disposition", "attachment")
		case "/storage/unknown.jpg":
			// 不声明 inline 的图片不开放计时信息。
		default:
			c.SetHeader("Content-Disposition", "inline")
		}
		c.Next()
	}, StorageCacheMiddleware()).StaticFS("/", NoDirListFS(root))
	for _, tc := range []struct {
		path, byteRange string
		code            int
		timing          string
	}{
		{"hero.png", "", 200, "null"},
		{"hero_full-1-1234abcd.jpg", "", 200, "null"},
		{"hero.png", "bytes=0-2", 206, "null"},
		{"hero.png", "bytes=99-", 416, ""},
		{"missing.png", "", 404, ""},
		{"attachment.jpg", "", 200, ""},
		{"unknown.jpg", "", 200, ""},
		{"clip.mp4", "", 200, ""},
		{"doc.pdf", "", 200, ""},
		{"font.woff2", "", 200, ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "/storage/"+tc.path, nil)
		if tc.byteRange != "" {
			req.Header.Set("Range", tc.byteRange)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		h := rec.Result().Header
		if rec.Code != tc.code || h.Get("Timing-Allow-Origin") != tc.timing || h.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s %s 状态 %d，响应头 %v", tc.path, tc.byteRange, rec.Code, h)
		}
	}
}

func TestStorageCacheShapeValidButMissing(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, "123_thumb-1-ab12cd34.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatalf("落盘失败: %v", err)
	}
	router := newCacheProbeRouter(t, root)

	cases := []struct {
		name   string
		target string
	}{
		{"同形但文件不存在（换图后旧变体被清理）", "/storage/123_thumb-9-fedcba98.jpg"},
		{"同形但文件不存在（变体生成失败只留 DB 行）", "/storage/456_full-2-0011aabb.jpg"},
		{"同形但附件不存在", "/storage/999999_medium-1-deadbeef.jpg"},
		{"同形但带查询串", "/storage/123_thumb-9-fedcba98.jpg?v=3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.target, nil))
			if w.Code != http.StatusNotFound {
				t.Fatalf("GET %s → 状态码 = %d，期望 404", tc.target, w.Code)
			}
			if got := w.Header().Get("Cache-Control"); got != okRevalidate {
				t.Errorf("GET %s → Cache-Control = %q，期望 %q（形状合法但不存在的路径不得拿 immutable）",
					tc.target, got, okRevalidate)
			}
		})
	}
}

func TestStorageCacheShapeAndStatusBothMatter(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"123_thumb-1-ab12cd34.jpg", "123_thumb.jpg", "123.png"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x"), 0o644); err != nil {
			t.Fatalf("落盘失败: %v", err)
		}
	}
	router := newCacheProbeRouter(t, root)

	cases := []struct {
		name     string
		target   string
		want     string
		wantCode int
	}{
		{"形状命中 + 200", "/storage/123_thumb-1-ab12cd34.jpg", okImmutable, http.StatusOK},
		{"形状命中 + 404", "/storage/123_thumb-1-ffffffff.jpg", okRevalidate, http.StatusNotFound},
		{"形状不命中 + 200", "/storage/123.png", okRevalidate, http.StatusOK},
		{"形状不命中（旧格式变体）+ 200", "/storage/123_thumb.jpg", okRevalidate, http.StatusOK},
		{"形状不命中 + 404", "/storage/nope.png", okRevalidate, http.StatusNotFound},
		{"形状不匹配（大写 hash）", "/storage/123_thumb-1-AB12CD34.jpg", okRevalidate, http.StatusNotFound},
		{"形状不匹配（7 位 hash）", "/storage/123_thumb-1-ab12cd3.jpg", okRevalidate, http.StatusNotFound},
		{"形状不匹配（无 generation）", "/storage/123_thumb-ab12cd34.jpg", okRevalidate, http.StatusNotFound},
		{"目录请求（禁列表）", "/storage/", okRevalidate, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.target, nil))
			if got := w.Header().Get("Cache-Control"); got != tc.want {
				t.Errorf("GET %s → Cache-Control = %q，期望 %q", tc.target, got, tc.want)
			}
			if w.Code != tc.wantCode {
				t.Errorf("GET %s → 状态码 = %d，期望 %d", tc.target, w.Code, tc.wantCode)
			}
			if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("GET %s → X-Content-Type-Options = %q，期望 nosniff", tc.target, got)
			}
		})
	}
}
