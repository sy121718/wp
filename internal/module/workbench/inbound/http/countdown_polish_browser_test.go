package workbenchhttp

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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

// TestEditorCountdownPolishBrowser 的草稿、发布文件和浏览器均与运行中的工作台隔离。
func TestEditorCountdownPolishBrowser(t *testing.T) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"countdown","type":"core.countdown","props":{"targetDate":"2030-01-03 03:04:05 ","showDays":true}},{"id":"long","type":"core.countdown","props":{"targetDate":"2366-01-01T00:00:00Z","showDays":true}},{"id":"expired","type":"core.countdown","props":{"targetDate":"2000-01-01T00:00:00Z","showDays":false}},{"id":"hours","type":"core.countdown","props":{"targetDate":"2030-01-03T11:04:05.123+08:00","showDays":false}}]}`)
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		cp, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance))
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	router := newInspectorRouter(t)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/media/category/tree", func(c *web.Ctx) { c.JSON(200, map[string]any{"code": 200, "message": "", "data": []any{}}) })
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
	router.GET("/editor", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(map[string]any{"pageId": "countdown-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "倒计时验收", "pageId": "countdown-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
		for _, route := range []string{"/published", "/published-parent"} {
			pageRaw := raw
			if route == "/published-parent" {
				var doc map[string]any
				if e := json.Unmarshal(raw, &doc); e != nil {
					c.String(500, "%s", e)
					return
				}
				settings := doc["settings"].(map[string]any)
				settings["theme"] = map[string]any{"typography": map[string]any{"body": map[string]any{"fontFamily": "Arial, sans-serif"}}}
				doc["root"] = []any{map[string]any{"id": "parent", "type": "core.container", "props": map[string]any{"layout": map[string]any{"engine": "flex", "flex": map[string]any{"direction": "column", "align": "flex-start", "gap": "16px"}}}, "children": doc["root"]}}
				var e error
				pageRaw, e = json.Marshal(doc)
				if e != nil {
					c.String(500, "%s", e)
					return
				}
			}
			markup, e := compile(pageRaw, builder.CompileModePublish)
			if e != nil {
				c.String(422, "%s", e)
				return
			}
			a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "countdown-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: route})
			if e != nil {
				c.String(500, "%s", e)
				return
			}
			locator, e := store.PutArtifact(a)
			if e == nil {
				e = active.Activate(route, locator)
			}
			if e != nil {
				c.String(500, "%s", e)
				return
			}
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
	router.GET("/published-parent", servePublished)
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/countdown_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("倒计时浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "COUNTDOWN-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
