package workbenchhttp

import (
	"context"
	"fmt"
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

// TestEditorBreadcrumbPolishBrowser 使用真实工作台面包屑与编译器，草稿和发布产物仅存在于本次测试进程。
func TestEditorBreadcrumbPolishBrowser(t *testing.T) {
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
	var compileCount atomic.Int64
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		compileCount.Add(1)
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		cp, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithCurrentPath("/products/pods"), builder.WithLanguage("zh-CN"))
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	normal := []map[string]any{{"label": "首页", "url": "/target/home"}, {"label": "产品中心", "url": "/target/products?from=crumb&lang=zh#section"}, {"label": "当前页面", "url": "/target/current?from=current#section"}}
	many := make([]map[string]any, 20)
	for i := range many {
		many[i] = map[string]any{"label": fmt.Sprintf("层级%02d", i+1), "url": fmt.Sprintf("/target/level%d", i+1)}
	}
	cases := map[string]map[string]any{
		"normal":   {"items": normal, "jsonLd": true},
		"word":     {"items": []map[string]any{{"label": "首页", "url": "/target/home"}, {"label": strings.Repeat("W", 60), "url": "/target/word?from=crumb#section"}, {"label": strings.Repeat("W", 60)}}},
		"chinese":  {"items": []map[string]any{{"label": "首页", "url": "/target/home"}, {"label": strings.Repeat("中文层级", 15), "url": "/target/chinese"}, {"label": "当前页面"}}},
		"max20":    {"items": many, "jsonLd": true},
		"hidehome": {"items": normal, "hideHome": true},
		"locked":   {"items": normal},
	}
	for _, device := range []string{"desktop", "tablet", "mobile"} {
		cases["hide-"+device] = map[string]any{"items": normal, "advanced": map[string]any{"hideOn": map[string]any{device: true}}}
	}
	documents := map[string][]byte{}
	for name, props := range cases {
		raw, e := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": []any{map[string]any{"id": "breadcrumb", "type": "core.breadcrumb", "props": props, "locked": name == "locked"}}})
		if e != nil {
			t.Fatal(e)
		}
		documents[name] = raw
	}
	saved := append([]byte(nil), documents["word"]...)
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	publishDocument := func(raw []byte, path string) error {
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			return e
		}
		art, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "breadcrumb-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: path})
		if e != nil {
			return e
		}
		locator, e := store.PutArtifact(art)
		if e != nil {
			return e
		}
		if e = active.Activate(path, locator); e != nil {
			return e
		}
		resolved, _, e := active.ActiveArtifact(store, path)
		if e != nil {
			return e
		}
		if string(resolved.Entries["index.html"]) != markup {
			return fmt.Errorf("发布产物回读字节不一致")
		}
		return nil
	}
	for name, raw := range documents {
		if e := publishDocument(raw, "/layout/"+name); e != nil {
			t.Fatal(e)
		}
	}
	router := newInspectorRouter(t)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{}, "total": 0}})
	})
	router.GET("/target/:name", func(c *web.Ctx) {
		c.Bytes(200, "text/html; charset=utf-8", []byte("<!doctype html><title>面包屑导航目标</title><p id=section>目标</p>"))
	})
	router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
	view.InstallOnRouter(router)
	router.Group("").Fragment().POST("/workbench/settings", projecthttp.WorkbenchSettingsPanel)
	router.Group("").Fragment().POST("/workbench/seo-score-panel", projecthttp.WorkbenchSeoScorePanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.GET("/fixture/state", func(c *web.Ctx) {
		mu.Lock()
		defer mu.Unlock()
		c.JSON(200, map[string]any{"compilations": compileCount.Load(), "version": version, "saved": json.RawMessage(saved)})
	})
	static := func(c *web.Ctx, path string) {
		before := compileCount.Load()
		resolved, _, e := active.ActiveArtifact(store, path)
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.SetHeader("X-Compile-Delta", fmt.Sprint(compileCount.Load()-before))
		c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	}
	router.GET("/fixture/layout", func(c *web.Ctx) {
		raw, ok := documents[c.QueryValue("case")]
		if !ok {
			c.WriteHeader(404)
			return
		}
		if c.QueryValue("mode") == "preview" {
			markup, e := compile(raw, builder.CompileModePreview)
			if e != nil {
				c.String(422, "%s", e)
				return
			}
			c.Bytes(200, "text/html; charset=utf-8", []byte(markup))
			return
		}
		static(c, "/layout/"+c.QueryValue("case"))
	})
	router.GET("/editor", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, e := json.Marshal(map[string]any{"pageId": "breadcrumb-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		if e != nil {
			c.WriteHeader(500)
			return
		}
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "面包屑验收", "pageId": "breadcrumb-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	router.POST("/fixture/publish", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		if e := publishDocument(raw, "/published"); e != nil {
			c.String(500, "%s", e)
			return
		}
		c.WriteHeader(204)
	})
	router.GET("/published", func(c *web.Ctx) { static(c, "/published") })
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 240*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/breadcrumb_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("面包屑浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "BREADCRUMB-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
