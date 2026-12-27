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

	mediadto "go_wp/internal/module/media/dto"
	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// TestEditorMediaPolishBrowser 使用真实工作台与编译器，草稿和媒体仅存在于本次测试进程。
func TestEditorMediaPolishBrowser(t *testing.T) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"image","type":"core.image","props":{"src":{"desktop":"BASE/media/one.svg","tablet":"BASE/media/two.svg","mobile":"BASE/media/three.svg"},"alt":"单图初始","clickAction":"lightbox"}},{"id":"images","type":"core.imagecarousel","props":{"items":[{"url":"BASE/media/one.svg","title":"轮播一"},{"url":"BASE/media/two.svg","title":"轮播二"}],"perView":{"desktop":1,"tablet":1,"mobile":1},"showArrows":true,"showDots":true,"effect":"fade","captionPosition":"below"}},{"id":"gallery","type":"core.gallery","props":{"items":[{"url":"BASE/media/one.svg","alt":"初始图片"}],"clickAction":"lightbox","mode":"grid"}},{"id":"slider","type":"core.slider","props":{"showArrows":true,"showDots":true,"perView":{"desktop":1,"tablet":1,"mobile":1}},"children":[{"id":"slide-one","type":"core.container","props":{"tag":"div"},"children":[{"id":"slide-heading","type":"core.heading","props":{"text":"第一屏内容"}}]}]},{"id":"infobox","type":"core.infoboxcarousel","props":{"items":[{"visualType":"number","iconText":"01","title":"信息卡标题","content":"信息卡正文"}]}}]}`)
	base := ""
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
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
	router := newInspectorRouter(t)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/media/:name", func(c *web.Ctx) {
		c.Bytes(200, "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="480" height="320"><rect width="480" height="320" fill="#2d6a74"/><circle cx="240" cy="160" r="80" fill="#e6b566"/></svg>`))
	})
	router.POST("/workbench/preview/node", (&Handle{}).NodePreview).JSON()
	router.GET("/api/content/collections", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"collections": []any{}}})
	})
	router.GET("/api/media/category/tree", func(c *web.Ctx) { c.JSON(200, map[string]any{"code": 200, "message": "", "data": []any{}}) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		q, err := binding.Query[mediadto.ListReq](c)
		if err != nil {
			c.String(400, "%v", err)
			return
		}
		items := []mediadto.AttachmentResp{}
		for i, name := range []string{"one.svg", "two.svg", "three.svg"} {
			items = append(items, mediadto.AttachmentResp{ID: uint64(i + 1), URL: base + "/media/" + name, FileName: name, MimeType: "image/svg+xml", FileType: "image"})
		}
		limit := q.Limit
		if limit <= 0 || limit > 100 {
			limit = 20
		}
		pg := pagination.NewPage(int64(len(items)), q.Page, limit)
		start := pagination.PageOffset(pg.Page, limit)
		data := mediadto.ListResp{List: items[start:min(start+limit, len(items))], Total: pg.Total, Page: pg.Page, Limit: limit, Pagination: pg}
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": data})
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
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		meta, _ := json.Marshal(map[string]any{"pageId": "media-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "媒体验收", "pageId": "media-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	router.GET("/published", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "media-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
		c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	defer server.Close()
	base = server.URL
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/media_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("媒体综合浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "MEDIA-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
