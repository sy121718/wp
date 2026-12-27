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

// TestEditorDividerBadgePolishBrowser 用真实工作台 + 真实编译器验收分隔线与徽章：
// 三端设备切换、对齐与外边距的组合、空宽度对齐兜底、长文案折行，
// 以及逐笔历史、撤销重做、保存重开、发布静态回读。
// 草稿、发布产物与浏览器均与运行中的工作台隔离。
func TestEditorDividerBadgePolishBrowser(t *testing.T) {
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
	// dv1：宽度分端 + 作者外边距分端 + 对齐（单值），用来验证对齐不被后写的外边距吃掉。
	// dv2：未设宽度 + 右对齐 → 兜底半宽；嵌入文案用来验证长文本折行。
	// dv3：页脚分隔线的真实形状（width:auto + 对称外边距 + 居中），必须保留作者外边距。
	// bd1：徽章长文案。
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"dv1","type":"core.divider","props":{"style":"solid","weight":"1px","align":"center","advanced":{"width":{"desktop":"60%","tablet":"55%","mobile":"50%"},"margin":{"desktop":{"left":"40px"},"tablet":{"left":"32px"},"mobile":{"left":"24px"}}}}},{"id":"dv2","type":"core.divider","props":{"inset":{"kind":"text","text":"或者"},"align":"right"}},{"id":"dv3","type":"core.divider","props":{"align":"center","advanced":{"width":{"desktop":"auto","tablet":"auto","mobile":"auto"},"margin":{"desktop":{"left":"24px","right":"24px"},"tablet":{"left":"16px","right":"16px"},"mobile":{"left":"16px","right":"16px"}}}}},{"id":"bd1","type":"core.badge","props":{"text":"新品","variant":"solid","color":"#2563eb"}}]}`)
	initial := append([]byte(nil), saved...)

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
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/media/category/tree", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": []any{}})
	})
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
	router.POST("/fixture/reset", func(c *web.Ctx) {
		mu.Lock()
		defer mu.Unlock()
		saved = append([]byte(nil), initial...)
		version++
		c.WriteHeader(204)
	})
	router.GET("/editor", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(map[string]any{"pageId": "dividerbadge-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "分隔线与徽章验收", "pageId": "dividerbadge-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	// 发布走真实链路：编译 → LocalStore(PutArtifact) → LocalPublicationStore(Activate) → ActiveArtifact 静态回读。
	router.POST("/fixture/publish", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "dividerbadge-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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

	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/dividerbadge_polish2_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("分隔线/徽章浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "DIVIDER-BADGE-POLISH2-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
