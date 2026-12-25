package builtin

import (
	publish "go_wp/pkg/publish"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"go_wp/pkg/web"
)

func setupRedirectFixture(t *testing.T) {
	t.Helper()
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	pub := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}

	page, err := publish.NewArtifact([]byte("<html>plain</html>"), &publish.Manifest{
		ManifestSchemaVersion: 1, PageDocumentSchemaVersion: 1,
		SourceID: "p1", SourceType: publish.SourceTypePage,
		CanonicalPath: "/plain-path", SourceHash: "h", BuildInputHash: "h",
	})
	if err != nil {
		t.Fatalf("构造页面产物失败: %v", err)
	}
	loc, err := store.PutArtifact(page)
	if err != nil {
		t.Fatalf("落盘页面产物失败: %v", err)
	}
	if err = pub.Activate("/plain-path", loc); err != nil {
		t.Fatalf("激活页面产物失败: %v", err)
	}

	ra, err := publish.NewRedirectArtifact("/new-path", 301)
	if err != nil {
		t.Fatalf("构造重定向产物失败: %v", err)
	}
	rloc, err := store.PutRedirect(ra)
	if err != nil {
		t.Fatalf("落盘重定向产物失败: %v", err)
	}
	if err = pub.Activate("/old-path", rloc); err != nil {
		t.Fatalf("激活重定向产物失败: %v", err)
	}
}

func redirectTestRouter() *web.Router {
	r := web.New(nil)

	g := r.Group("/site", SiteRedirectMiddleware("/site"))
	g.GET("/*rest", func(c *web.Ctx) { c.String(http.StatusOK, "static-face") })
	return r
}

func TestSiteRedirectMiddleware(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		wantStatus int
		wantLoc    string
	}{

		{"旧路径 301", "/site/old-path", http.StatusMovedPermanently, "/new-path"},
		{"旧路径带尾斜杠 301", "/site/old-path/", http.StatusMovedPermanently, "/new-path"},

		{"普通页面放行", "/site/plain-path/", http.StatusOK, ""},

		{"未激活路径放行", "/site/never-activated/", http.StatusOK, ""},

		{"index 别名 301", "/site/index", http.StatusMovedPermanently, "/site/"},
		{"index 带尾斜杠 301", "/site/index/", http.StatusMovedPermanently, "/site/"},
		{"子目录 index.html 别名 301", "/site/about/index.html", http.StatusMovedPermanently, "/site/about"},

		{"规整后站内旧路径 301", "/site/../site/old-path", http.StatusMovedPermanently, "/new-path"},
		{"真正越界路径放行", "/site/../../etc/passwd", http.StatusOK, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupRedirectFixture(t)
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			redirectTestRouter().ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("%s 状态码应为 %d，实际 %d", tc.path, tc.wantStatus, w.Code)
			}
			if tc.wantLoc != "" && w.Header().Get("Location") != tc.wantLoc {
				t.Fatalf("%s Location 应为 %q，实际 %q", tc.path, tc.wantLoc, w.Header().Get("Location"))
			}
		})
	}
}

func TestIndexAliasRedirectRootPrefix(t *testing.T) {
	if target, ok := indexAliasRedirectOf("", "/index"); !ok || target != "/" {
		t.Fatalf("根前缀 /index 应重定向到 /，实际 (%q, %v)", target, ok)
	}
	if target, ok := indexAliasRedirectOf("", "/about/index.html"); !ok || target != "/about" {
		t.Fatalf("根前缀 /about/index.html 应重定向到 /about，实际 (%q, %v)", target, ok)
	}
}

func TestRedirectTargetOfRejectsTamperedEntry(t *testing.T) {
	for _, payload := range []string{
		`{"targetPath":"javascript:alert(1)","statusCode":301}`,
		`{"targetPath":"//evil.example/phish","statusCode":302}`,
		`{"targetPath":"/admin","statusCode":301}`,
		`{"targetPath":"/ok","statusCode":307}`,
		`{"targetPath":"no-slash","statusCode":301}`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "redirect.json"), []byte(payload), 0o644); err != nil {
			t.Fatal(err)
		}
		if target, code, ok := redirectTargetOf(siteTarget{index: true, dir: dir}); ok {
			t.Fatalf("非法 redirect.json %s 不应放行，实际 (%q, %d)", payload, target, code)
		}
	}
}

func TestSiteRedirectSetsNoStoreOnGuardedDir(t *testing.T) {
	setupRedirectFixture(t)
	guardPath := filepath.Join(publish.ActiveRoot(), "old-path", publish.GuardMetaFileName)
	if err := os.WriteFile(guardPath, []byte(`{"type":"members"}`), 0o644); err != nil {
		t.Fatalf("写入 guard.json 失败: %v", err)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/site/old-path", nil)
	redirectTestRouter().ServeHTTP(w, req)
	if w.Code != http.StatusMovedPermanently {
		t.Fatalf("状态码应为 %d，实际 %d", http.StatusMovedPermanently, w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("受保护目录重定向应带 private, no-store，实际 %q", got)
	}
}
