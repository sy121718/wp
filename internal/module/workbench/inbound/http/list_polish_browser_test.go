package workbenchhttp

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// TestEditorListPolishBrowser 的草稿、发布文件和浏览器均与运行中的工作台隔离。
func TestEditorListPolishBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("设置 GOWP_EDITOR_BROWSER=1 使用独立 Chromium")
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	enhance, err := templates.StaticJS("enhance.js")
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := builder.ComponentSchemas()
	if err != nil {
		t.Fatal(err)
	}
	schemaJSON, err := json.Marshal(schemas)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	version := 1
	base := ""
	var compilations atomic.Int64
	saved := listPolishDocument(t, "editor")
	compile := func(raw []byte, mode builder.CompileMode, compact bool) (string, error) {
		compilations.Add(1)
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		opts := []builder.CompileOption{builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance)}
		if compact {
			opts = append(opts, builder.WithThemeSettings(&builder.ThemeSettings{Surface: builder.ThemeSurface{Density: "compact"}}))
		}
		cp, e := builder.Compile(p, opts...)
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	router := newInspectorRouter(t)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/fixture/compile-count", func(c *web.Ctx) { c.JSON(200, map[string]any{"count": compilations.Load()}) })
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{}, "total": 0}})
	})
	router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
	view.InstallOnRouter(router)
	router.Group("").Fragment().POST("/workbench/settings", projecthttp.WorkbenchSettingsPanel)
	router.Group("").Fragment().POST("/workbench/seo-score-panel", projecthttp.WorkbenchSeoScorePanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.GET("/fixture/layout", func(c *web.Ctx) {
		raw := listPolishDocument(t, c.QueryValue("mode"))
		mode := builder.CompileModePublish
		if c.QueryValue("mode") == "preview" {
			mode = builder.CompileModePreview
		}
		markup, e := compile(raw, mode, c.QueryValue("mode") == "compact")
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", []byte(markup))
	})
	router.GET("/editor", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(map[string]any{"pageId": "list-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "列表验收", "pageId": "list-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
	})
	preview := func(c *web.Ctx) {
		raw := []byte(c.PostFormValue("draftDocument"))
		if len(raw) == 0 {
			mu.Lock()
			raw = append([]byte(nil), saved...)
			mu.Unlock()
		}
		markup, e := compile(raw, builder.CompileModePreview, false)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", []byte(injectEditorBridge(markup, func(_, f string) string { return f })))
	}
	router.GET("/workbench/preview", preview)
	router.POST("/workbench/preview", preview)
	router.POST("/workbench/preview/node", (&Handle{}).NodePreview).JSON()
	router.POST("/api/page/draft/save", func(c *web.Ctx) {
		type input struct {
			DraftDocument   json.RawMessage `json:"draftDocument"`
			ExpectedVersion int             `json:"expectedVersion"`
		}
		req, e := binding.JSON[input](c)
		if e != nil {
			c.WriteHeader(400)
			return
		}
		p, e := builder.ParsePage(req.DraftDocument)
		if e == nil {
			e = builder.ValidatePage(p)
		}
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if req.ExpectedVersion != version {
			c.WriteHeader(409)
			return
		}
		saved = append([]byte(nil), req.DraftDocument...)
		version++
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"draftVersion": version}})
	})
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	router.POST("/publish", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		markup, e := compile(raw, builder.CompileModePublish, false)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "list-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		locator, e := store.PutArtifact(a)
		if e == nil {
			e = active.Activate("/published", locator)
		}
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		c.WriteHeader(204)
	})
	servePublished := func(c *web.Ctx) {
		resolved, _, e := active.ActiveArtifact(store, c.Request().URL.Path)
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	}
	router.GET("/published", servePublished)
	server := httptest.NewServer(router)
	defer server.Close()
	base = server.URL
	saved = []byte(strings.ReplaceAll(string(saved), "BASE", base))
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/list_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("列表浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "LIST-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
func listPolishDocument(t *testing.T, mode string) []byte {
	t.Helper()
	item := func(text string) map[string]any {
		return map[string]any{"icon": "check", "text": text, "link": "#destination"}
	}
	node := func(id, style, align string, items []any) map[string]any {
		return map[string]any{"id": id, "type": "core.list", "props": map[string]any{"style": style, "align": align, "items": items}}
	}
	roots := []any{}
	for _, style := range []string{"icon", "number", "dot"} {
		for _, align := range []string{"left", "center", "right"} {
			roots = append(roots, node(style+"-"+align, style, align, []any{item("Same short label"), item(strings.Repeat("中文长标签完整可读。", 25)), item(strings.Repeat("LongUnbrokenToken", 25))}))
		}
	}
	roots = append(roots, node("empty", "icon", "left", []any{}))
	many := []any{}
	for range 120 {
		many = append(many, item("多条列表内容"))
	}
	roots = append(roots, node("many", "number", "left", many))
	if mode == "editor" {
		roots = []any{node("editable", "icon", "left", []any{item("初始列表项"), item("第二列表项")})}
	}
	b, e := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": roots})
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestListPolishIncompleteCompilation(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"", " \t\n　"} {
		raw, err := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": []any{map[string]any{"id": "incomplete-list", "type": "core.list", "props": map[string]any{"items": []any{map[string]any{"text": text, "link": "#destination"}}}}}})
		if err != nil {
			t.Fatal(err)
		}
		page, err := builder.ParsePage(raw)
		if err != nil {
			t.Fatal(err)
		}
		preview, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePreview))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(preview.HTML, `data-sky-incomplete="true"`) {
			t.Fatalf("空文本链接预览应为不完整占位: %s", preview.HTML)
		}
		if _, err = builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish)); !errors.Is(err, core.ErrIncompleteNode) {
			t.Fatalf("空文本链接须阻止发布: %v", err)
		}
	}
	page, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"empty-list","type":"core.list","props":{"items":[]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	published, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(published.HTML, "sky-incomplete") {
		t.Fatal("合法空列表不应标记为不完整")
	}
}
