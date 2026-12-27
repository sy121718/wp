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

// TestEditorTextPolishBrowser 使用真实工作台与编译器，草稿和发布产物仅存在于本次测试进程。
func TestEditorTextPolishBrowser(t *testing.T) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"text","type":"core.text","props":{"text":"<p>保留段落 <a href=\"BASE/target\">正文链接</a></p><table><caption>交付清单</caption><thead><tr><th>项目</th><th>说明</th><th>状态</th></tr></thead><tbody><tr><td>界面</td><td>完整说明</td><td>完成</td></tr></tbody></table><p><img src=\"BASE/wide.svg\" alt=\"测试图片\" width=\"2000\" height=\"1000\"></p><pre>保留代码</pre>"}}]}`)
	complexDocument := append([]byte(nil), saved...)
	sources := map[string]string{}
	for _, name := range builder.UIAssetFiles() {
		js, e := templates.StaticJS("ui/" + name)
		if e != nil {
			t.Fatal(e)
		}
		sources[name] = js
	}
	base := ""
	var compileCount atomic.Int64
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		compileCount.Add(1)
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		cp, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithUIStyle(templates.UICSS()), builder.WithUISources(sources))
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	router := newInspectorRouter(t)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/wide.svg", func(c *web.Ctx) {
		c.Bytes(200, "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="2000" height="1000"><rect width="2000" height="1000" fill="#e8eef5"/></svg>`))
	})
	router.GET("/target", func(c *web.Ctx) { c.String(200, "正文链接目标") })
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{}, "total": 0}})
	})
	router.POST("/workbench/preview/node", (&Handle{}).NodePreview).JSON()
	router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
	view.InstallOnRouter(router)
	router.Group("").Fragment().POST("/workbench/settings", projecthttp.WorkbenchSettingsPanel)
	router.Group("").Fragment().POST("/workbench/seo-score-panel", projecthttp.WorkbenchSeoScorePanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.GET("/fixture/layout", func(c *web.Ctx) {
		before := compileCount.Load()
		resolved, _, e := active.ActiveArtifact(store, "/layout/"+c.QueryValue("case"))
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.SetHeader("X-Compile-Delta", fmt.Sprint(compileCount.Load()-before))
		c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	})
	router.POST("/fixture/reset", func(c *web.Ctx) {
		mu.Lock()
		defer mu.Unlock()
		if c.QueryValue("case") == "simple" {
			saved = []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"text","type":"core.text","props":{"text":"<p>简单正文</p>"}}]}`)
		} else {
			saved = append([]byte(nil), complexDocument...)
		}
		version++
		c.WriteHeader(204)
	})
	router.GET("/editor", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		meta, _ := json.Marshal(map[string]any{"pageId": "text-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "富文本验收", "pageId": "text-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
	})
	preview := func(c *web.Ctx) {
		raw := []byte(c.PostFormValue("draftDocument"))
		if len(raw) == 0 {
			mu.Lock()
			raw = append([]byte(nil), saved...)
			mu.Unlock()
		}
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		markup, e := compile(raw, builder.CompileModePreview)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", []byte(injectEditorBridge(markup, func(_, f string) string { return f })))
	}
	router.GET("/workbench/preview", preview)
	router.POST("/workbench/preview", preview)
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
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "text-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
		resolved, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		if len(resolved.Entries["index.html"]) == 0 {
			c.WriteHeader(500)
			return
		}
		c.WriteHeader(204)
	})
	router.GET("/published", func(c *web.Ctx) {
		before := compileCount.Load()
		resolved, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.SetHeader("X-Compile-Delta", fmt.Sprint(compileCount.Load()-before))
		c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	defer server.Close()
	base = server.URL
	word := strings.Repeat("Abcdef123456", 45)
	cases := map[string]map[string]any{
		"word":    {"text": "<p>" + word + "</p>"},
		"url":     {"text": "<p><a href=\"" + base + "/target\">https://example.test/" + word + "</a></p>"},
		"plain":   {"mode": "plaintext", "text": word},
		"chinese": {"text": "<p>" + strings.Repeat("中文内容需要完整阅读与自然换行。", 35) + "</p>"},
		"short":   {"text": "<table><caption>短表</caption><tr><th>项目</th><th>状态</th></tr><tr><td>界面</td><td>完成</td></tr></table>"},
		"long":    {"text": "<table><caption>长表</caption><tr><th>项目</th><th>说明</th><th>负责人</th><th>状态</th><th>时间</th></tr><tr><td>界面</td><td>" + strings.Repeat("中文说明保留完整。", 55) + word + "</td><td>周一</td><td>已完成</td><td>2026-11-28</td></tr></table>"},
		"pre":     {"text": "<pre>" + word + "</pre>"},
	}
	for name, props := range cases {
		raw, e := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": []any{map[string]any{"id": "text", "type": "core.text", "props": props}}})
		if e != nil {
			t.Fatal(e)
		}
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			t.Fatal(e)
		}
		path := "/layout/" + name
		art, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "text-" + name, SourceType: "page", Lang: "zh-CN", CanonicalPath: path})
		if e != nil {
			t.Fatal(e)
		}
		locator, e := store.PutArtifact(art)
		if e != nil {
			t.Fatal(e)
		}
		if e = active.Activate(path, locator); e != nil {
			t.Fatal(e)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/text_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("富文本综合浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "TEXT-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
