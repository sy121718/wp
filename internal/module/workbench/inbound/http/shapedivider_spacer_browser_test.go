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

	"github.com/gin-gonic/gin"
	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
)

// TestEditorShapeSpacerPolishBrowser 用真实工作台验收形状分隔线与间隔：
// 三端高度/继承/横溢、空高度画布的命中区、层漂移与翻转共存、
// 层数为 1 时的 DOM、逐笔历史、保存重开与发布静态回读。
func TestEditorShapeSpacerPolishBrowser(t *testing.T) {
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
	// divider / divider-empty 的三端高度显式留空：MergePropsDefaults 只补缺失键，
	// 空串保留，正好复现"作者清空高度"后的文档。space 的 mobile 留空以验证继承。
	initial := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[` +
		`{"id":"space","type":"core.spacer","props":{"advanced":{"height":{"desktop":"80px","tablet":"48px","mobile":""}}}},` +
		`{"id":"space-empty","type":"core.spacer","props":{"advanced":{"height":{"desktop":"","tablet":"","mobile":""}}}},` +
		`{"id":"divider","type":"core.shapedivider","props":{"shape":"wave","layers":3,"animate":"drift","color":"#2563eb","colorBack":"#f97316","advanced":{"height":{"desktop":"","tablet":"","mobile":""}}}},` +
		`{"id":"divider-empty","type":"core.shapedivider","props":{"shape":"wave","layers":1,"color":"#2563eb","colorBack":"#f97316","advanced":{"height":{"desktop":"","tablet":"","mobile":""}}}},` +
		`{"id":"divider-inherit","type":"core.shapedivider","props":{"shape":"wave","layers":1,"advanced":{"height":{"desktop":"","tablet":"96px","mobile":""}}}}` +
		`]}`)
	saved := append([]byte(nil), initial...)

	var compileCount atomic.Int64
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		compileCount.Add(1)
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

	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	router := newInspectorRouter(t)
	router.Use(func(c *gin.Context) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *gin.Context) { c.Status(204) })
	router.GET("/api/media/category/tree", func(c *gin.Context) {
		c.JSON(200, gin.H{"code": 200, "data": []any{}})
	})
	router.GET("/api/media/list", func(c *gin.Context) {
		c.JSON(200, gin.H{"code": 200, "data": gin.H{"list": []any{}, "total": 0}})
	})
	router.POST("/workbench/outline", (&Handle{}).OutlineTree)
	router.POST("/workbench/settings", view.HTMLFragment, projecthttp.WorkbenchSettingsPanel)
	router.POST("/workbench/seo-score-panel", view.HTMLFragment, projecthttp.WorkbenchSeoScorePanel)
	router.POST("/fixture/reset", func(c *gin.Context) {
		mu.Lock()
		defer mu.Unlock()
		saved = append([]byte(nil), initial...)
		version++
		c.Status(204)
	})
	router.GET("/editor", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(gin.H{"pageId": "shape-spacer-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": gin.H{"type": "page", "save": gin.H{"path": "/api/page/draft/save"}, "saveBody": gin.H{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "形状分隔线与间隔验收", "pageId": "shape-spacer-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
	})
	preview := func(c *gin.Context) {
		raw := []byte(c.PostForm("draftDocument"))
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
	router.POST("/fixture/publish", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "shape-spacer-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
		before := compileCount.Load()
		resolved, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.Header("X-Compile-Delta", fmt.Sprint(compileCount.Load()-before))
		c.Data(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 360*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/shapedivider_spacer_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("形状分隔线与间隔浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "SHAPE-SPACER-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
