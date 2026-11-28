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

	"github.com/gin-gonic/gin"
	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
)

// TestEditorFAQPolishBrowser 使用真实工作台与编译器，草稿和发布产物仅存在于本次测试进程。
func TestEditorFAQPolishBrowser(t *testing.T) {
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
	saved := faqPolishDocument("default")
	base := ""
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
	router.Use(func(c *gin.Context) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *gin.Context) { c.Status(204) })
	router.GET("/api/media/list", func(c *gin.Context) {
		c.JSON(200, gin.H{"code": 200, "data": gin.H{"list": []any{}, "total": 0}})
	})
	router.POST("/workbench/outline", (&Handle{}).OutlineTree)
	router.POST("/workbench/settings", view.HTMLFragment, projecthttp.WorkbenchSettingsPanel)
	router.POST("/workbench/seo-score-panel", view.HTMLFragment, projecthttp.WorkbenchSeoScorePanel)
	router.GET("/fixture/layout", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		if variant := c.Query("variant"); variant != "" {
			raw = faqPolishDocument(variant)
		}
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		c.Data(200, "text/html; charset=utf-8", []byte(markup))
	})
	router.GET("/editor", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		meta, _ := json.Marshal(gin.H{"pageId": "faq-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": gin.H{"type": "page", "save": gin.H{"path": "/api/page/draft/save"}, "saveBody": gin.H{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "常见问题验收", "pageId": "faq-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
	})
	preview := func(c *gin.Context) {
		raw := []byte(c.PostForm("draftDocument"))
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
		c.Data(200, "text/html; charset=utf-8", []byte(injectEditorBridge(markup, func(_, f string) string { return f })))
	}
	router.GET("/workbench/preview", preview)
	router.POST("/workbench/preview", preview)
	router.POST("/api/page/draft/save", func(c *gin.Context) {
		type input struct {
			DraftDocument   json.RawMessage `json:"draftDocument"`
			ExpectedVersion int             `json:"expectedVersion"`
		}
		req, e := binding.ParseJSON[input](c)
		if e != nil {
			c.Status(400)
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
			c.Status(409)
			return
		}
		saved = append([]byte(nil), req.DraftDocument...)
		version++
		c.JSON(200, gin.H{"code": 200, "data": gin.H{"draftVersion": version}})
	})
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	router.POST("/fixture/publish", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "faq-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
			c.Status(500)
			return
		}
		c.Status(204)
	})
	router.GET("/published", func(c *gin.Context) {
		resolved, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.Data(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	defer server.Close()
	base = server.URL
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/faq_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("常见问题综合浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "FAQ-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}

func faqPolishDocument(variant string) []byte {
	items := []any{map[string]any{"question": "第一条问题？", "answer": "<p>第一段 <strong>重点内容</strong>。</p><p>第二段说明。</p>", "open": true}, map[string]any{"question": "第二条问题？", "answer": "第二条答案"}, map[string]any{"question": "第三条问题？", "answer": "第三条答案"}}
	switch variant {
	case "long":
		items = []any{map[string]any{"question": strings.Repeat("W", 180), "answer": "<p>" + strings.Repeat("LongURLToken", 100) + "</p>", "open": true}}
	case "many":
		items = nil
		for i := 0; i < 50; i++ {
			items = append(items, map[string]any{"question": "问题" + strings.Repeat("一", i%3+1), "answer": "答案内容"})
		}
	}
	raw, err := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": []any{map[string]any{"id": "faq", "type": "core.faq", "props": map[string]any{"items": items}}}})
	if err != nil {
		panic(err)
	}
	return raw
}
