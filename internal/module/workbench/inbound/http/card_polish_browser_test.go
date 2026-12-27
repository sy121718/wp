package workbenchhttp

import (
	"context"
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
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// TestEditorCardPolishBrowser 的草稿、发布文件和浏览器均与运行中的工作台隔离。
func TestEditorCardPolishBrowser(t *testing.T) {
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
	sources := editorPropertyUISources(t)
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
	saved := cardPolishDocument(t, "editor")
	compile := func(raw []byte, mode builder.CompileMode, compact bool) (string, error) {
		compilations.Add(1)
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		opts := []builder.CompileOption{builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithUIStyle(templates.UICSS()), builder.WithUISources(sources)}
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
	router.GET("/api/media/category/tree", func(c *web.Ctx) { c.JSON(200, map[string]any{"code": 200, "message": "", "data": []any{}}) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{map[string]any{"id": "card-image", "url": base + "/image.svg?picked=1", "mime_type": "image/svg+xml", "file_name": "card-picked.svg"}}, "total": 1}})
	})
	router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
	view.InstallOnRouter(router)
	router.Group("").Fragment().POST("/workbench/settings", projecthttp.WorkbenchSettingsPanel)
	router.Group("").Fragment().POST("/workbench/seo-score-panel", projecthttp.WorkbenchSeoScorePanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.GET("/image.svg", func(c *web.Ctx) {
		c.Bytes(200, "image/svg+xml", []byte("<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"1200\" height=\"600\"><rect width=\"1200\" height=\"600\" fill=\"#91a9b1\"/></svg>"))
	})
	router.GET("/fixture/layout", func(c *web.Ctx) {
		raw := cardPolishDocument(t, c.QueryValue("mode"))
		markup, e := compile(raw, builder.CompileModePublish, c.QueryValue("mode") == "compact")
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
		meta, _ := json.Marshal(map[string]any{"pageId": "card-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "卡片验收", "pageId": "card-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "card-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/card_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("卡片浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "CARD-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
func cardPolishDocument(t *testing.T, mode string) []byte {
	t.Helper()
	card := func(id, title, tag, text, label string, image bool) map[string]any {
		p := map[string]any{"title": title, "titleTag": tag, "text": text, "label": label, "buttonLink": "#destination"}
		if image {
			p["imageSrc"] = "BASE/image.svg"
		}
		return map[string]any{"id": id, "type": "core.card", "props": p}
	}
	roots := []any{}
	for _, tag := range []string{"h2", "h3", "h4", "h5"} {
		roots = append(roots, card(tag, "卡片标题 "+tag, tag, "<p>正文在标题之后，按钮之前。</p>", "查看详情", true))
	}
	roots = append(roots, card("long", "长中文标题"+strings.Repeat("内容可读", 10), "h3", "<p>"+strings.Repeat("完整正文持续可读。", 30)+"</p>", "了解更多", true), card("token", strings.Repeat("LongUnbrokenTitle", 10), "h3", "<p>"+strings.Repeat("LongURLToken", 30)+"</p>", strings.Repeat("LongButtonLabel", 3), true), card("noimage", "纯文字卡片", "h3", "<p>纯文字正文</p>", "查看详情", false), card("nobutton", "无按钮卡片", "h3", "<p>只展示内容</p>", "", true))
	if mode == "edge" {
		roots = []any{card("empty", "", "h3", "", "", false), card("edge-media", "窄父级图文卡片", "h4", "<p>嵌套正文</p>", "详情", true)}
	}
	if mode == "editor" {
		roots = []any{card("editable", "初始卡片标题", "h3", "<p>初始卡片正文</p>", "初始按钮", true)}
	}
	wrap := func(id string, children []any, query bool, horizontal bool) []any {
		style := map[string]any{"containerQuery": query}
		if horizontal {
			style["cardLayout"] = "horizontal"
		}
		return []any{map[string]any{"id": id, "type": "core.container", "props": map[string]any{"styleEx": style}, "children": children}}
	}
	if mode == "query" {
		roots = wrap("query", roots, true, false)
	}
	if mode == "horizontal" {
		roots = wrap("horizontal", roots, true, true)
	}
	if mode == "nested" || mode == "edge" {
		roots = wrap("outer", wrap("inner", roots, true, false), true, true)
	}
	b, e := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": roots})
	if e != nil {
		t.Fatal(e)
	}
	return b
}
