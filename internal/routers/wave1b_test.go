package routers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/publish"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/web"
)

func TestIsControlPlanePathBoundaries(t *testing.T) {
	mustMatch := []string{
		"/api", "/api/v1/products",
		"/admin", "/admin/roles",
		"/workbench", "/workbench/preview",
		"/storage", "/storage/a.png",
		"/static", "/static/app.js",
		"/livez", "/readyz",
		"/analytics/collect", "/payment/notify",
	}
	for _, p := range mustMatch {
		if !isControlPlanePath(p) {
			t.Errorf("%q 应被识别为控制面路径", p)
		}
	}
	mustNotMatch := []string{
		"/api-docs", "/api-reference/v1",
		"/admin-guide", "/workbench-notes",
		"/storage-info", "/static-pages",
		"/livez-status", "/readyz-check",
		"/analytics", "/payment",
		"/", "/about",
	}
	for _, p := range mustNotMatch {
		if isControlPlanePath(p) {
			t.Errorf("%q 是合法访客路径，不应被误判为控制面", p)
		}
	}
}

func TestSiteFaceCanonicalRedirectBeforePrecompressed(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	plain := []byte("<!doctype html><html><body>" + strings.Repeat("<p>about</p>", 200) + "</body></html>")
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	pub := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
	a, err := publish.NewArtifact(plain, &publish.Manifest{
		ManifestSchemaVersion: publish.ManifestSchemaVersion, PageDocumentSchemaVersion: 1,
		SourceID: "p-about", SourceType: publish.SourceTypePage,
		CanonicalPath: "/about", SourceHash: "h", BuildInputHash: "h",
	})
	if err != nil {
		t.Fatal(err)
	}
	loc, err := store.PutArtifact(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := pub.Activate("/about", loc); err != nil {
		t.Fatal(err)
	}

	asm := &assembly{}
	r := web.New(nil)
	r.Group(siteFacePath, asm.siteFaceChain(siteFacePath)...).Stream().GET("/{path...}", func(c *web.Ctx) {
		c.AbortWithStatus(http.StatusNotFound)
	})

	req := httptest.NewRequest(http.MethodGet, "/site/about?ref=1", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusMovedPermanently {
		t.Fatalf("带 gzip 访问 /site/about 应先 301 重定向到规范目录，实际 %d", w.Code)
	}
	if got := w.Header().Get("Location"); got != "/site/about/?ref=1" {
		t.Fatalf("Location 应为 /site/about/?ref=1，实际 %q", got)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/site/about/", nil)
	req2.Header.Set("Accept-Encoding", "gzip")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK || w2.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("带尾斜杠请求应正常命中 gzip 200，实际 status=%d enc=%q", w2.Code, w2.Header().Get("Content-Encoding"))
	}
}

func TestStorageRouteUsesConfiguredUploadLocalDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "probe.txt"), []byte("custom-storage-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upload.Close() })
	if err := upload.Init(upload.Config{Enabled: true, DefaultProvider: "local", LocalDir: dir, BaseURL: "http://127.0.0.1/storage"}); err != nil {
		t.Fatal(err)
	}

	r := web.New(nil)
	storage := r.Group("/storage", storageSecurityHeadersMiddleware(), fontCORSHeadersMiddleware(), builtin.StorageCacheMiddleware())
	storage.StaticFS("/", builtin.NoDirListFS(upload.LocalDir()))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/storage/probe.txt", nil))
	if w.Code != http.StatusOK || w.Body.String() != "custom-storage-ok" {
		t.Fatalf("/storage 应从 upload.LocalDir() 托管文件，实际 status=%d body=%q", w.Code, w.Body.String())
	}
}

type blockingDepTarget struct {
	started chan struct{}
	release chan struct{}
	done    atomic.Bool
}

func (b *blockingDepTarget) MarkStaleByDependency(_ context.Context, _, _ string) ([]string, error) {
	return []string{"page-1"}, nil
}

func (b *blockingDepTarget) MarkProjectStaleByDependency(context.Context, string, string, string) ([]string, error) {
	return []string{"page-1"}, nil
}

func (b *blockingDepTarget) RebuildStale(_ context.Context, _ []string) error {
	close(b.started)
	<-b.release
	b.done.Store(true)
	return nil
}

func TestAssemblySplitShutdownDrainsFanoutAfterBackgroundStop(t *testing.T) {
	fanout := publish.NewFanout()
	target := &blockingDepTarget{started: make(chan struct{}), release: make(chan struct{})}
	fanout.Register(publish.SourceTypePage, target)
	fanout.SetRebuilder(publish.SourceTypePage, target)

	var bgStopped atomic.Bool
	var observerUnreg atomic.Bool
	asm := &Assembly{
		inner: &assembly{
			fanout:                fanout,
			unregisterCDNObserver: func() { observerUnreg.Store(true) },
		},
		stops: []func(){func() { bgStopped.Store(true) }},
	}

	asm.StopBackground()
	if !bgStopped.Load() {
		t.Fatal("StopBackground 应停止后台任务")
	}
	if observerUnreg.Load() {
		t.Fatal("StopBackground 不应提前注销 CDN 观察器")
	}

	// 模拟 HTTP 排空期间仍在途的请求触发 fanout 重建。
	fanout.Invalidate(context.Background(), "page", "p1")
	select {
	case <-target.started:
	case <-time.After(2 * time.Second):
		t.Fatal("StopBackground 后投递的 fanout 重建任务被提前丢弃")
	}

	doneCh := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		doneCh <- asm.WaitAfterHTTP(ctx)
	}()
	time.Sleep(30 * time.Millisecond)
	close(target.release)
	if err := <-doneCh; err != nil {
		t.Fatalf("WaitAfterHTTP 失败: %v", err)
	}
	if !target.done.Load() {
		t.Fatal("WaitAfterHTTP 返回时 fanout 重建任务尚未完成")
	}
	if !observerUnreg.Load() {
		t.Fatal("WaitAfterHTTP 完成后应注销 CDN 观察器")
	}
}
