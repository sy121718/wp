package builtin

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/auth"
	"go_wp/pkg/web"
)

// prepareActiveEntry 在临时产物根下建一条 active 软链，模拟一次真实发布。
func prepareActiveEntry(t *testing.T, entry, hash string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("GO_WP_ARTIFACT_ROOT", root)

	artifactDir := filepath.Join(root, "artifacts", hash)
	if err := os.MkdirAll(artifactDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifactDir, "index.html"), []byte("<html>page</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "public", "active", filepath.FromSlash(entry))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(filepath.Dir(link), artifactDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rel, link); err != nil {
		t.Fatal(err)
	}
}

func runSiteCache(t *testing.T, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	router := web.New(nil)
	router.Use(SiteCacheMiddleware())
	router.GET("/*path", func(c *web.Ctx) {
		if etag := c.GetHeader("If-None-Match"); etag != "" && etag == c.Writer().Header().Get("ETag") {
			c.WriteHeader(http.StatusNotModified)
			return
		}
		c.String(http.StatusOK, "<html>page</html>")
	})
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// TestSiteCacheSetsETagAndCacheControl 钉住公开页面的缓存语义：
// 产物哈希即 ETag，缓存头允许短期复用与重新验证。
func TestSiteCacheSetsETagAndCacheControl(t *testing.T) {
	prepareActiveEntry(t, "about", "abc123")
	rec := runSiteCache(t, "/about", nil)

	if got := rec.Header().Get("ETag"); got != `W/"abc123"` {
		t.Errorf("ETag 应为弱 ETag（取产物目录名），得到 %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != siteCacheControl {
		t.Errorf("Cache-Control = %q，期望 %q", got, siteCacheControl)
	}
}

// TestSiteCacheAllows304 钉住条件请求：同一 ETag 回来时不重发正文。
func TestSiteCacheAllows304(t *testing.T) {
	prepareActiveEntry(t, "about", "abc123")
	rec := runSiteCache(t, "/about", map[string]string{"If-None-Match": `W/"abc123"`})
	if rec.Code != http.StatusNotModified {
		t.Fatalf("同 ETag 应回 304，实际 %d", rec.Code)
	}
}

// TestSiteCacheKeepsGuardNoStore 钉住受保护页面不被覆盖：
// AccessGuard 已经写过 no-store，本中间件必须让开。
func TestSiteCacheKeepsGuardNoStore(t *testing.T) {
	prepareActiveEntry(t, "members", "def456")
	router := web.New(nil)
	router.Use(web.PrivateNoStore, SiteCacheMiddleware())
	router.GET("/*path", func(c *web.Ctx) { c.String(http.StatusOK, "guarded") })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/members", nil))
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("受保护页面的缓存头被覆盖成 %q", got)
	}
}

// TestSiteCacheSkipsUnknownPath 钉住 404：没有产物就不该发 ETag。
func TestSiteCacheSkipsUnknownPath(t *testing.T) {
	prepareActiveEntry(t, "about", "abc123")
	rec := runSiteCache(t, "/nope", nil)
	if got := rec.Header().Get("ETag"); got != "" {
		t.Errorf("未命中产物不应发 ETag，得到 %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); strings.Contains(got, "public") {
		t.Errorf("未命中产物不应写 public 缓存，得到 %q", got)
	}
}

func TestSiteCacheWeakETagSeparatesGzipVariant(t *testing.T) {
	prepareActiveEntry(t, "about", "abc123")
	gzPath := filepath.Join(os.Getenv("GO_WP_ARTIFACT_ROOT"), "artifacts", "abc123", "index.html.gz")
	if err := os.WriteFile(gzPath, []byte("gz"), 0o644); err != nil {
		t.Fatal(err)
	}
	plain := runSiteCache(t, "/about", nil)
	if got := plain.Header().Get("ETag"); got != `W/"abc123"` {
		t.Errorf("未接受 gzip 时应为弱 ETag W/\"abc123\"，得到 %q", got)
	}
	if got := plain.Header().Get("Vary"); !strings.Contains(strings.ToLower(got), "accept-encoding") {
		t.Errorf("非压缩请求也应带 Vary: Accept-Encoding，得到 %q", got)
	}
	gz := runSiteCache(t, "/about", map[string]string{"Accept-Encoding": "gzip"})
	if got := gz.Header().Get("ETag"); got != `W/"abc123-gz"` {
		t.Errorf("gzip 协商时应区分 -gz 后缀，得到 %q", got)
	}
	if got := gz.Header().Get("Vary"); !strings.Contains(strings.ToLower(got), "accept-encoding") {
		t.Errorf("压缩协商请求应带 Vary: Accept-Encoding，得到 %q", got)
	}
}

func TestSiteCacheSkipsInternalMetadata(t *testing.T) {
	prepareActiveEntry(t, "about", "abc123")
	rec := runSiteCache(t, "/about/manifest.json", nil)
	if got := rec.Header().Get("ETag"); got != "" {
		t.Errorf("内部元数据不应发 ETag，得到 %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); strings.Contains(got, "public") {
		t.Errorf("内部元数据不应写 public 缓存，得到 %q", got)
	}
}

func TestSiteCacheMiddlewareWithEdgeMaxAge(t *testing.T) {
	prepareActiveEntry(t, "shop", "edge789")
	router := web.New(nil)
	router.Use(SiteCacheMiddlewareWith(3600))
	router.GET("/*path", func(c *web.Ctx) { c.String(http.StatusOK, "ok") })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/shop", nil))
	want := "public, max-age=60, s-maxage=3600, stale-while-revalidate=300"
	if got := rec.Header().Get("Cache-Control"); got != want {
		t.Fatalf("Cache-Control = %q，期望 %q", got, want)
	}

	// 受保护页面依然不会被 s-maxage 覆盖。
	guarded := web.New(nil)
	guarded.Use(web.PrivateNoStore, SiteCacheMiddlewareWith(3600))
	guarded.GET("/*path", func(c *web.Ctx) { c.String(http.StatusOK, "guarded") })

	gRec := httptest.NewRecorder()
	guarded.ServeHTTP(gRec, httptest.NewRequest(http.MethodGet, "/shop", nil))
	if got := gRec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("受保护页面缓存头不应被覆盖: %q", got)
	}
}

func TestAccessGuardPreservesExistingVaryHeader(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	if err := auth.Init(auth.Config{}); err != nil {
		t.Fatalf("初始化会话密钥失败: %v", err)
	}
	newGuardTestSite(t, map[string]guardTestEntry{
		"members-only": {HTML: "<html><body>SECRET</body></html>", Access: passwordGuard(t, "s3cret")},
	})

	r := web.New(nil)
	r.Use(func(c *web.Ctx) {
		c.SetHeader("Vary", "Origin")
		c.Next()
	})
	r.Use(AccessGuardMiddleware(""))
	r.POST(AccessUnlockPath, AccessUnlockHandler())
	r.NoRoute(func(c *web.Ctx) { c.String(http.StatusOK, "CONTENT") })

	_, cookies := guardUnlock(r, "/members-only", "s3cret")
	rec := guardGet(r, "/members-only", cookies...)
	if rec.Code != http.StatusOK {
		t.Fatalf("解锁后应放行，实际 %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("受保护页面应为 private, no-store，实际 %q", got)
	}
	vary := strings.ToLower(strings.Join(rec.Header().Values("Vary"), ","))
	if !strings.Contains(vary, "origin") || !strings.Contains(vary, "cookie") {
		t.Fatalf("Vary 应同时保留 Origin 和 Cookie，实际 %v", rec.Header().Values("Vary"))
	}
}
