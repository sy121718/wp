package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 静态挂载走尾段通配：整个子树一次接住，路由审计表里只多一条。
func TestStaticMountServesSubtree(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "js", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := New(nil)
	r.Static("/static", dir)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/js/app.js", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("静态子路径未命中: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("Content-Type 不符: %q", ct)
	}

	// 挂载点以外仍然 404，未被通配吞掉。
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/other/app.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("前缀外路径不应被命中，得到 %d", rec.Code)
	}
}

// 通配段只允许出现在末尾：中间位置的通配没有可吞的剩余段。
func TestWildcardOnlyMatchesTail(t *testing.T) {
	r := New(nil)
	r.GET("/a/{rest...}", func(c *Ctx) Result { return OK(c.Param("rest")) })

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/a/x/y/z", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("尾段通配未命中: %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "x/y/z") {
		t.Fatalf("通配参数应保留全部剩余段: %s", rec.Body.String())
	}

	// 空剩余段也能命中（挂载根目录本身）。
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/a/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("空剩余段应命中: %d", rec.Code)
	}
}

// 自定义兜底按注册的协议输出，且分组里声明对全表生效。
func TestNoRouteAndNoMethodFallbacks(t *testing.T) {
	r := New(nil)
	admin := r.Group("/admin")
	admin.NoRoute(func(c *Ctx) Result { return Err(http.StatusNotFound, "admin 里没有这个页面") })
	admin.GET("/x", func(c *Ctx) Result { return OK(nil) })

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/missing", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "admin 里没有这个页面") {
		t.Fatalf("兜底未生效: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// 分组外不命中该兜底（它是全表兜底，此处验证路由表共享语义）。
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/admin/x", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("方法不匹配应为 405: %d", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Fatalf("405 必须带 Allow: %q", allow)
	}
}

// 请求事实访问器：查询串、头、cookie 各读自己的来源。
func TestRequestAccessors(t *testing.T) {
	r := New(nil)
	r.GET("/p", func(c *Ctx) Result {
		out := map[string]any{
			"q":     c.QueryValue("q"),
			"d":     c.QueryDefault("missing", "fallback"),
			"n":     c.QueryInt("n"),
			"bool":  c.QueryBool("on"),
			"multi": c.QueryValues("m"),
			"hdr":   c.GetHeader("X-Test"),
			"ck":    c.CookieValue("sid"),
			"path":  c.FullPath(),
			"ip":    c.RemoteIP(),
		}
		return OK(out)
	})

	req := httptest.NewRequest(http.MethodGet, "/p?q=1&n=7&on=true&m=a&m=b", nil)
	req.Header.Set("X-Test", "yes")
	req.AddCookie(&http.Cookie{Name: "sid", Value: "abc"})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	body := rec.Body.String()
	for _, want := range []string{`"q":"1"`, `"d":"fallback"`, `"n":7`, `"bool":true`, `"hdr":"yes"`, `"ck":"abc"`, `"/p"`, `"a","b"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("访问器结果缺少 %s: %s", want, body)
		}
	}
}

// Redirect 只在真实跳转语义下使用，写出 3xx 与 Location。
func TestRedirectAndData(t *testing.T) {
	r := New(nil)
	r.GET("/go", func(c *Ctx) Result { return Redirect(http.StatusFound, "/login") })
	r.GET("/bin", func(c *Ctx) Result { return Bytes("text/csv; charset=utf-8", []byte("a,b\n")) })
	r.GET("/file", func(c *Ctx) Result { return File(filepath.Join(t.TempDir(), "nope.txt")) })

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/go", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login" {
		t.Fatalf("跳转不符: code=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bin", nil))
	if rec.Body.String() != "a,b\n" || !strings.Contains(rec.Header().Get("Content-Type"), "csv") {
		t.Fatalf("字节输出不符: %q %q", rec.Body.String(), rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/file", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("缺失文件应为 404: %d", rec.Code)
	}
}

// SSE：头先落、首帧可读、注释帧心跳与具名事件都按 EventSource 语义拼。
func TestSSEWritesFramesAndFlushes(t *testing.T) {
	r := New(nil)
	r.GET("/sse", func(c *Ctx) Result {
		return SSE(func(w SSEWriter) error {
			if err := w.Comment("connected"); err != nil {
				return err
			}
			return w.Event("progress", []byte(`{"percent":50}`))
		})
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sse", nil))

	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("SSE Content-Type 不符: %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, ": connected\n\n") {
		t.Fatalf("注释帧格式不符: %q", body)
	}
	if !strings.Contains(body, "event: progress\ndata: {\"percent\":50}\n\n") {
		t.Fatalf("事件帧格式不符: %q", body)
	}
}

// H 适配存量处理器：它自己写响应，dispatch 不再补渲染，也不改写成 204。
func TestHAdapterKeepsHandlerOwnWrites(t *testing.T) {
	r := New(nil)
	r.GET("/legacy", handlerFunc(func(c *Ctx) {
		c.JSON(http.StatusCreated, map[string]string{"id": "p1"})
	}))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/legacy", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("状态码应沿用处理器写出的值: %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"id":"p1"`) {
		t.Fatalf("正文不符: %s", rec.Body.String())
	}
}

// gin 风格的写出方法：String/Bytes/WriteHeader 各写各的，重复写出被忽略。
func TestCtxWriterCompat(t *testing.T) {
	r := New(nil)
	r.GET("/text", handlerFunc(func(c *Ctx) { c.String(http.StatusOK, "纯文本") }))
	r.GET("/bytes", handlerFunc(func(c *Ctx) { c.Bytes(http.StatusOK, "application/pdf", []byte("%PDF")) }))
	r.GET("/twice", handlerFunc(func(c *Ctx) {
		c.WriteHeader(http.StatusAccepted)
		c.WriteHeader(http.StatusTeapot) // 重复写出必须忽略
		c.String(http.StatusInternalServerError, "不该出现")
	}))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/text", nil))
	if rec.Body.String() != "纯文本" || !strings.Contains(rec.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("文本出口不符: %q %q", rec.Body.String(), rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bytes", nil))
	if rec.Body.String() != "%PDF" || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("字节出口不符: %q %q", rec.Body.String(), rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/twice", nil))
	if rec.Code != http.StatusAccepted || rec.Body.String() != "" {
		t.Fatalf("重复写出应被忽略: code=%d body=%q", rec.Code, rec.Body.String())
	}
}
