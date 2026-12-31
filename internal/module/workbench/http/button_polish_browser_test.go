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

	projecthttp "go_wp/internal/module/project/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// TestEditorButtonPolishBrowser 的草稿、发布文件和浏览器均与运行中的工作台隔离。
func TestEditorButtonPolishBrowser(t *testing.T) {
	runButtonCanvasBrowser(t, "button_polish_browser.cjs", "BUTTON-POLISH-OK", false)
}

// 每次运行均使用独立的内存草稿与临时发布目录，AI 夹具仅开放写页面入口。
func runButtonCanvasBrowser(t *testing.T, fixture, marker string, ai bool) {
	t.Helper()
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
	uiSources := make(map[string]string, len(builder.UIAssetFiles()))
	for _, name := range builder.UIAssetFiles() {
		source, e := templates.StaticJS("ui/" + name)
		if e != nil {
			t.Fatal(e)
		}
		uiSources[name] = source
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
	saved := buttonPolishDocument(t, "editor")
	if ai {
		saved = []byte(`{"settings":{"layout":{"mode":"full"}},"root":[]}`)
	}
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		compilations.Add(1)
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		opts := []builder.CompileOption{builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithUISources(uiSources), builder.WithUIStyle(templates.UICSS())}
		cp, e := builder.Compile(p, opts...)
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	router := newInspectorRouter(t)
	router.GET("/api/content/collections", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"collections": []any{}}})
	})
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/fixture/compile-count", func(c *web.Ctx) { c.JSON(200, map[string]any{"count": compilations.Load()}) })
	router.GET("/landing", func(c *web.Ctx) {
		c.Bytes(200, "text/html; charset=utf-8", []byte("<!doctype html><html><body><main id=target>按钮目标</main></body></html>"))
	})
	router.GET("/landing/saved", func(c *web.Ctx) {
		c.Bytes(200, "text/html; charset=utf-8", []byte("<!doctype html><html><body><main>保存后按钮目标</main></body></html>"))
	})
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
		raw := buttonPolishDocument(t, c.QueryValue("mode"))
		mode := builder.CompileModePublish
		if c.QueryValue("mode") == "preview" {
			mode = builder.CompileModePreview
		}
		markup, e := compile(raw, mode)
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
		meta, _ := json.Marshal(map[string]any{"pageId": "button-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"canAccess": func(path string, methods ...string) bool {
			return ai && path == "/api/ai/chat" && len(methods) == 1 && methods[0] == "POST"
		}, "title": "按钮验收", "pageId": "button-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
	})
	preview := func(c *web.Ctx) {
		raw := []byte(c.PostFormValue("draftDocument"))
		if len(raw) == 0 {
			mu.Lock()
			raw = append([]byte(nil), saved...)
			mu.Unlock()
		}
		markup, e := compile(raw, builder.CompileModePreview)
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
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "button-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
	ctx, cancel := context.WithTimeout(t.Context(), 480*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/"+fixture, server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("%s 浏览器验收失败: %v", fixture, e)
	}
	if !strings.Contains(string(out), marker) {
		t.Fatal("浏览器未完成全部断言")
	}
}

func buttonPolishDocument(t *testing.T, mode string) []byte {
	t.Helper()
	node := func(id, text string, block map[string]bool, hidden bool) map[string]any {
		return map[string]any{"id": id, "type": "core.button", "hidden": hidden, "props": map[string]any{"text": text, "action": "internal", "value": "/landing", "block": block}}
	}
	wrap := func(id string, children []any) map[string]any {
		return map[string]any{"id": id, "type": "core.container", "props": map[string]any{"advanced": map[string]any{"padding": map[string]any{"desktop": map[string]string{"top": "12px", "bottom": "12px", "left": "16px", "right": "16px"}}}}, "children": children}
	}
	roots := []any{wrap("primary", []any{node("normal", "了解更多", nil, false), node("token", strings.Repeat("W", 200), nil, false), node("chinese", strings.Repeat("立即了解我们的产品与服务。", 10), nil, false)})}
	for mask := 0; mask < 8; mask++ {
		block := map[string]bool{"desktop": mask&1 != 0, "tablet": mask&2 != 0, "mobile": mask&4 != 0}
		suffix := string(rune('0' + mask))
		roots = append(roots, wrap("pair-"+suffix, []any{node("hidden-"+suffix, "隐藏按钮", block, true), node("visible-"+suffix, "可见按钮", block, false)}))
		advancedHidden := node("hidden-advanced-"+suffix, "高级隐藏按钮", block, true)
		advancedHidden["props"].(map[string]any)["advanced"] = map[string]any{"customCss": "display: flex", "tabletCss": "display: flex", "mobileCss": "display: flex", "margin": map[string]any{"desktop": map[string]string{"top": "1px"}}}
		advancedVisible := node("visible-advanced-"+suffix, "高级可见按钮", block, false)
		advancedVisible["props"].(map[string]any)["advanced"] = map[string]any{"customCss": "display: flex", "tabletCss": "display: flex", "mobileCss": "display: flex", "margin": map[string]any{"desktop": map[string]string{"top": "1px"}}}
		roots = append(roots, wrap("advanced-pair-"+suffix, []any{advancedHidden, advancedVisible}))
	}
	for _, pos := range []string{"prefix", "suffix", "top", "bottom"} {
		n := node("icon-"+pos, strings.Repeat("W", 200), nil, false)
		n["props"].(map[string]any)["icon"] = map[string]any{"source": "builtin", "name": "check", "position": pos, "size": "24px", "spacing": "8px"}
		roots = append(roots, wrap("wrap-icon-"+pos, []any{n}))
	}
	ext := node("external", "打开外链", nil, false)
	ep := ext["props"].(map[string]any)
	ep["action"] = "external"
	ep["value"] = "BASE/landing?source=external#target"
	ep["target"] = "blank"
	ep["rel"] = "sponsored"
	roots = append(roots, wrap("wrap-external", []any{ext}))
	if mode == "editor" {
		roots = []any{wrap("editor-wrap", []any{node("editable", "初始按钮", nil, false), node("editor-hidden", "隐藏按钮", map[string]bool{"desktop": true, "tablet": true, "mobile": true}, true)})}
	}
	raw, err := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": roots})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
