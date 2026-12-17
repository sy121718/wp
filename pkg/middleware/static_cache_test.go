package middleware

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"go_wp/pkg/builder/editor"
	"go_wp/pkg/web"
)

// countingOpenFS 只统计中间件对资产的 Open（即 fs.ReadFile 的读取），Stat 直接透传不计。
type countingOpenFS struct {
	fsys  fs.FS
	mu    sync.Mutex
	opens map[string]int
}

func newCountingOpenFS(fsys fs.FS) *countingOpenFS {
	return &countingOpenFS{fsys: fsys, opens: map[string]int{}}
}

func (c *countingOpenFS) Open(name string) (fs.File, error) {
	c.mu.Lock()
	c.opens[name]++
	c.mu.Unlock()
	return c.fsys.Open(name)
}

func (c *countingOpenFS) Stat(name string) (fs.FileInfo, error) {
	return fs.Stat(c.fsys, name)
}

func (c *countingOpenFS) openCount(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.opens[name]
}

func assertVaryAcceptEncoding(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	for _, value := range rec.Header().Values("Vary") {
		for _, field := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(field), "Accept-Encoding") {
				return
			}
		}
	}
	t.Fatalf("缺少 Vary: Accept-Encoding，实际 Vary=%q", rec.Header().Values("Vary"))
}

func TestStaticCacheGzipImmutableETagAnd304(t *testing.T) {
	body := "body{color:red}" + strings.Repeat("\n.x{}", 300)
	assets := fstest.MapFS{
		"css/theme.min.css":    {Data: []byte(body)},
		"css/theme.min.css.gz": {Data: gzipBytes(t, body)},
	}
	version, err := editor.Version(assets)
	if err != nil || version == "" {
		t.Fatalf("计算资产版本失败: %v", err)
	}
	r := web.New(nil)
	r.Group("/static",
		StaticCacheMiddleware(assets),
		PrecompressedStaticMiddleware(assets),
		StaticGzipMiddleware(),
	).StaticFS("/", http.FS(assets))

	req := httptest.NewRequest(http.MethodGet, "/static/css/theme.min.css?v="+version, nil)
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
	assertVaryAcceptEncoding(t, rec)
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("缺少 ETag")
	}
	if rec.Body.Len() < 2 || rec.Body.Bytes()[0] != 0x1f || rec.Body.Bytes()[1] != 0x8b {
		t.Fatal("响应体不是 gzip 字节流")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/static/css/theme.min.css?v="+version, nil)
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
	assertVaryAcceptEncoding(t, rec2)

	// 伪造版本：不得 immutable，退回可校验短缓存。
	req3 := httptest.NewRequest(http.MethodGet, "/static/css/theme.min.css?v=random", nil)
	rec3 := httptest.NewRecorder()
	r.ServeHTTP(rec3, req3)
	if cc := rec3.Header().Get("Cache-Control"); strings.Contains(cc, "immutable") || !strings.Contains(cc, "no-cache") {
		t.Fatalf("伪造版本不应 immutable，应退回短缓存: %q", cc)
	}
	if rec3.Header().Get("ETag") == "" {
		t.Fatal("伪造版本仍应给 ETag 供校验")
	}
	assertVaryAcceptEncoding(t, rec3)

	// 未带版本查询串：同样退回短缓存。
	req4 := httptest.NewRequest(http.MethodGet, "/static/css/theme.min.css", nil)
	rec4 := httptest.NewRecorder()
	r.ServeHTTP(rec4, req4)
	if cc := rec4.Header().Get("Cache-Control"); strings.Contains(cc, "immutable") || !strings.Contains(cc, "no-cache") {
		t.Fatalf("无版本查询串不应 immutable: %q", cc)
	}
	assertVaryAcceptEncoding(t, rec4)
}

func TestStaticCacheVaryOnAllBranches(t *testing.T) {
	assets := fstest.MapFS{
		"css/ui.css": {Data: []byte("body{}")},
	}

	t.Run("静态资源不存在", func(t *testing.T) {
		r := web.New(nil)
		r.Group("/static",
			StaticCacheMiddleware(assets),
			PrecompressedStaticMiddleware(assets),
		).StaticFS("/", http.FS(assets))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/css/missing.css", nil))
		if rec.Code == http.StatusOK {
			t.Fatalf("缺失资产不应 200，实际 %d", rec.Code)
		}
		assertVaryAcceptEncoding(t, rec)
	})

	t.Run("非 /static 路径", func(t *testing.T) {
		r := web.New(nil)
		r.Use(StaticCacheMiddleware(assets))
		r.GET("/ping", func(c *web.Ctx) { c.String(http.StatusOK, "pong") })
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("状态 %d", rec.Code)
		}
		assertVaryAcceptEncoding(t, rec)
	})

	t.Run("未传资产 FS", func(t *testing.T) {
		r := web.New(nil)
		r.Use(StaticCacheMiddleware())
		r.GET("/ping", func(c *web.Ctx) { c.String(http.StatusOK, "pong") })
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("状态 %d", rec.Code)
		}
		assertVaryAcceptEncoding(t, rec)
	})
}

func TestStaticCacheDoesNotRereadOnSecondRequest(t *testing.T) {
	body := "body{color:blue}" + strings.Repeat("\n.p{}", 200)
	assets := fstest.MapFS{
		"css/app.css":    {Data: []byte(body)},
		"css/app.css.gz": {Data: gzipBytes(t, body)},
	}
	counted := newCountingOpenFS(assets)
	r := web.New(nil)
	r.Group("/static",
		StaticCacheMiddleware(counted),
		PrecompressedStaticMiddleware(counted),
		StaticGzipMiddleware(),
	).StaticFS("/", http.FS(assets))

	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/static/css/app.css", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec1 := request()
	if rec1.Code != http.StatusOK {
		t.Fatalf("首次状态 %d", rec1.Code)
	}
	etag1 := rec1.Header().Get("ETag")
	if counted.openCount("css/app.css") != 1 || counted.openCount("css/app.css.gz") != 1 {
		t.Fatalf("首次请求应各读一次：原文件 %d，.gz %d", counted.openCount("css/app.css"), counted.openCount("css/app.css.gz"))
	}

	rec2 := request()
	if rec2.Code != http.StatusOK {
		t.Fatalf("二次状态 %d", rec2.Code)
	}
	if rec2.Header().Get("ETag") != etag1 {
		t.Fatalf("同一内容 ETag 不应变化：%q -> %q", etag1, rec2.Header().Get("ETag"))
	}
	if counted.openCount("css/app.css") != 1 || counted.openCount("css/app.css.gz") != 1 {
		t.Fatalf("二次请求不应重复 ReadFile：原文件 %d，.gz %d", counted.openCount("css/app.css"), counted.openCount("css/app.css.gz"))
	}

	// 文件变化（mtime/size 改变）后必须重新读取并更新 ETag。
	oldMod := time.Unix(1700000000, 0)
	newMod := oldMod.Add(time.Minute)
	newBody := body + "\n.extra{}"
	assets["css/app.css"] = &fstest.MapFile{Data: []byte(newBody), ModTime: oldMod}
	assets["css/app.css.gz"] = &fstest.MapFile{Data: gzipBytes(t, body), ModTime: oldMod}
	_ = request() // 以相同 oldMod 写入；先让缓存记住该签名
	assets["css/app.css"] = &fstest.MapFile{Data: []byte(newBody), ModTime: newMod}
	newGz := gzipBytes(t, newBody)
	assets["css/app.css.gz"] = &fstest.MapFile{Data: newGz, ModTime: newMod}

	rec3 := request()
	if rec3.Code != http.StatusOK {
		t.Fatalf("变更后状态 %d", rec3.Code)
	}
	if rec3.Header().Get("ETag") == etag1 {
		t.Fatal("内容变化后 ETag 不应保持不变")
	}
	if rec3.Body.String() != string(newGz) {
		t.Fatal("内容变化后应返回新的 .gz 字节")
	}
	if counted.openCount("css/app.css") != 3 || counted.openCount("css/app.css.gz") != 3 {
		t.Fatalf("变更后应重新读取：原文件 %d，.gz %d", counted.openCount("css/app.css"), counted.openCount("css/app.css.gz"))
	}
}
