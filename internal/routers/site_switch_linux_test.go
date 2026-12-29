package routers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

// TestSiteRequestPinsArtifact 在缓存头形成之后交换目录，单个请求必须读到同版正文，首次未命中也不能穿透。
func TestSiteRequestPinsArtifact(t *testing.T) {
	for _, prefix := range []string{"", "/site"} {
		for _, path := range []string{"/en/a/", "/en/new/"} {
			t.Run(prefix+path, func(t *testing.T) {
				t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
				fs := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
				old, next := publish.ArtifactLocator("old"), publish.ArtifactLocator("new")
				for _, name := range []string{"old", "new"} {
					dir := filepath.Join(publish.DefaultArtifactRoot(), "artifacts", name)
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(name), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if err := fs.Activate("/en/a", old); err != nil {
					t.Fatal(err)
				}
				r := web.New(nil)
				chain := (&assembly{}).siteFaceChain(prefix)
				serve := chain[len(chain)-1]
				chain[len(chain)-1] = func(c *web.Ctx) {
					if err := fs.Switch(t.Context(), []publish.PathChange{{Path: "/en/a", Before: old, After: next}, {Path: "/en/new", After: next}}); err != nil {
						t.Fatal(err)
					}
					serve(c)
				}
				r.Group(prefix, chain...).GET("/{path...}", func(c *web.Ctx) { c.AbortWithStatus(404) })
				get := func(r *web.Router) *httptest.ResponseRecorder {
					w := httptest.NewRecorder()
					r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+path, nil))
					return w
				}
				first := get(r)
				if strings.Contains(path, "new") {
					if first.Code != 404 {
						t.Fatalf("旧请求穿透到新入口：%d", first.Code)
					}
				} else if first.Code != 200 || first.Body.String() != "old" || first.Header().Get("ETag") != `W/"old"` {
					t.Fatalf("旧响应不一致：%d %s %v", first.Code, first.Body, first.Header())
				}
				live := web.New(nil)
				(&assembly{}).setupStaticFace(live)
				last := get(live)
				if last.Code != 200 || last.Body.String() != "new" || last.Header().Get("ETag") != `W/"new"` {
					t.Fatalf("新请求未读取新版：%d %s %v", last.Code, last.Body, last.Header())
				}
			})
		}
	}
}

// TestSiteSwitchGuardAndGzip 在重定向判断和权限检查之间换代，不能混用两版的权限和压缩正文。
func TestSiteSwitchGuardAndGzip(t *testing.T) {
	for _, prefix := range []string{"", "/site"} {
		t.Run(prefix+"/guard", func(t *testing.T) {
			t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
			fs := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
			old, next := publish.ArtifactLocator("public"), publish.ArtifactLocator("locked")
			var compressed []byte
			for _, loc := range []publish.Locator{old, next} {
				dir := filepath.Join(publish.DefaultArtifactRoot(), loc.Key)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				body := []byte(loc.Key)
				gz, err := publish.GzipDeterministic(body)
				if err != nil {
					t.Fatal(err)
				}
				files := map[string][]byte{"index.html": body, "index.html.gz": gz}
				if loc == next {
					files[publish.GuardMetaFileName] = []byte(`{"type":"password"}`)
					files[publish.GuardPageFileName] = []byte("login")
				} else {
					compressed = gz
				}
				for name, data := range files {
					if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := fs.Activate("/en/a", old); err != nil {
				t.Fatal(err)
			}
			r := web.New(nil)
			chain := (&assembly{}).siteFaceChain(prefix)
			// AccessGuardMiddleware 在下标 2 先锁定本请求产物版本，再在下标 3（SiteRedirectMiddleware）前切换目录，
			// 验证权限检查、重定向与压缩正文全程锁定同一版本，绝不跨代混用。
			nextMW := chain[3]
			chain[3] = func(c *web.Ctx) {
				if err := fs.Switch(t.Context(), []publish.PathChange{{Path: "/en/a", Before: old, After: next}}); err != nil {
					t.Fatal(err)
				}
				nextMW(c)
			}
			r.Group(prefix, chain...).GET("/{path...}", func(c *web.Ctx) { c.AbortWithStatus(404) })
			get := func(router *web.Router, method, path, header, value string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, prefix+path, nil)
				if header != "" {
					req.Header.Set(header, value)
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				return w
			}
			live := web.New(nil)
			(&assembly{}).setupStaticFace(live)
			if w := get(live, "HEAD", "/en/a/", "", ""); w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("ETag") != `W/"public"` {
				t.Fatalf("HEAD 错误：%+v", w)
			}
			if w := get(live, "GET", "/en/a/", "Range", "bytes=0-2"); w.Code != 206 || w.Body.String() != "art" {
				t.Fatalf("Range 错误：%+v", w)
			}
			if prefix != "" {
				if w := get(live, "GET", "/en/a?q=1", "", ""); w.Code != 301 || w.Header().Get("Location") != "/site/en/a/?q=1" {
					t.Fatalf("目录跳转丢失参数：%+v", w)
				}
			}
			w := get(r, "GET", "/en/a/", "Accept-Encoding", "gzip")
			if w.Code != 200 || w.Header().Get("ETag") != `W/"public-gz"` || w.Header().Get("Content-Encoding") != "gzip" || !bytes.Equal(w.Body.Bytes(), compressed) {
				t.Fatalf("旧请求权限、ETag 或压缩正文跨版本：%+v", w)
			}
			w = get(live, "GET", "/en/a/", "Accept-Encoding", "gzip")
			if w.Code != 403 || w.Header().Get("Cache-Control") != "private, no-store" || w.Body.String() != "login" {
				t.Fatalf("新请求未按新版拒绝：%+v", w)
			}
		})
	}
}

// TestSiteParentChildGET 走真实 Host 快照和访客中间件，分别比对父页、子页及独立撤销后的正文。
func TestSiteParentChildGET(t *testing.T) {
	router, parent, parentGzip, _ := makeProfileSite(t)
	space, err := publish.PublicationStoreForSpace(publish.ActiveRoot(), "site-a")
	if err != nil {
		t.Fatal(err)
	}
	check := func(path, encoding string, code int, body []byte) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "https://shop.example.com"+path, nil)
		req.Header.Set("Accept-Encoding", encoding)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != code || (body != nil && !bytes.Equal(body, w.Body.Bytes())) {
			t.Fatalf("GET %s (%s) 返回 %d，%d 字节，期望 %d，%d 字节", path, encoding, w.Code, w.Body.Len(), code, len(body))
		}
	}
	check("/demo", "", 200, parent)
	const path = "/demo/checkout"
	child := []byte("<!doctype html><p>结算页</p>")
	artifact, err := publish.NewArtifact(child, &publish.Manifest{
		ManifestSchemaVersion:     publish.ManifestSchemaVersion,
		PageDocumentSchemaVersion: 1, SourceID: "checkout", SourceType: publish.SourceTypePage, CanonicalPath: path,
	})
	if err != nil {
		t.Fatal(err)
	}
	store := publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	loc, err := store.PutArtifact(artifact)
	if err != nil {
		t.Fatal(err)
	}
	if err := space.Activate(path, loc); err != nil {
		t.Fatal(err)
	}
	check("/demo", "", 200, parent)
	check("/demo", "gzip", 200, parentGzip)
	check(path, "", 200, child)
	check("/demo/%23entry", "", 404, nil)
	check("/demo/%23entry/index.html", "", 404, nil)
	req := httptest.NewRequest(http.MethodGet, "https://other.example.com"+path, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 404 {
		t.Fatalf("未知 Host 读到页面：%d", w.Code)
	}
	if err := space.Deactivate("/demo"); err != nil {
		t.Fatal(err)
	}
	check("/demo", "", 404, nil)
	check(path, "", 200, child)
}
