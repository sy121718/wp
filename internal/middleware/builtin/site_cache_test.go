package builtin

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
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
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(SiteCacheMiddleware())
	router.GET("/*path", func(c *gin.Context) {
		if etag := c.GetHeader("If-None-Match"); etag != "" && etag == c.Writer.Header().Get("ETag") {
			c.Status(http.StatusNotModified)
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

	if got := rec.Header().Get("ETag"); got != `"abc123"` {
		t.Errorf("ETag 应直接取产物目录名，得到 %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != siteCacheControl {
		t.Errorf("Cache-Control = %q，期望 %q", got, siteCacheControl)
	}
}

// TestSiteCacheAllows304 钉住条件请求：同一 ETag 回来时不重发正文。
func TestSiteCacheAllows304(t *testing.T) {
	prepareActiveEntry(t, "about", "abc123")
	rec := runSiteCache(t, "/about", map[string]string{"If-None-Match": `"abc123"`})
	if rec.Code != http.StatusNotModified {
		t.Fatalf("同 ETag 应回 304，实际 %d", rec.Code)
	}
}

// TestSiteCacheKeepsGuardNoStore 钉住受保护页面不被覆盖：
// AccessGuard 已经写过 no-store，本中间件必须让开。
func TestSiteCacheKeepsGuardNoStore(t *testing.T) {
	prepareActiveEntry(t, "members", "def456")
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Next()
	}, SiteCacheMiddleware())
	router.GET("/*path", func(c *gin.Context) { c.String(http.StatusOK, "guarded") })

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
	if got := rec.Header().Get("Cache-Control"); got != siteCacheControl {
		t.Errorf("未命中产物的 Cache-Control = %q", got)
	}
}
