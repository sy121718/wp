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

	"fmt"
	"github.com/gin-gonic/gin"
	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
)

// TestEditorArticleListPolishBrowser 使用真实工作台与编译器，草稿和媒体仅存在于本次测试进程。
func TestEditorArticleListPolishBrowser(t *testing.T) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article","collectionLimit":5,"display":"grid","columns":"3","pageSize":2,"showExcerpt":"on","showArrows":true,"showDots":true,"perViewDesktop":3,"perViewTablet":2,"perViewMobile":1,"slidesToScroll":2,"showImage":"on"}}]}`)
	base := ""
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		cp, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithCollectionResolver(articleListPolishSource{Base: base}))
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	router := newInspectorRouter(t)
	router.Use(func(c *gin.Context) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *gin.Context) { c.Status(204) })
	router.GET("/media/:name", func(c *gin.Context) {
		c.Data(200, "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="480" height="320"><rect width="480" height="320" fill="#2d6a74"/><circle cx="240" cy="160" r="80" fill="#e6b566"/></svg>`))
	})
	router.GET("/api/media/category/tree", func(c *gin.Context) { c.JSON(200, gin.H{"code": 200, "data": []any{}}) })
	router.GET("/api/media/list", func(c *gin.Context) {
		items := []any{}
		for i, name := range []string{"one.svg", "two.svg", "three.svg"} {
			items = append(items, gin.H{"id": i + 1, "url": base + "/media/" + name, "file_name": name, "mime_type": "image/svg+xml", "file_type": "image"})
		}
		c.JSON(200, gin.H{"code": 200, "data": gin.H{"list": items, "total": len(items)}})
	})
	router.POST("/workbench/article-search", func(c *gin.Context) { c.JSON(200, gin.H{"code": 200, "data": []any{}}) })
	router.POST("/workbench/outline", (&Handle{}).OutlineTree)
	router.POST("/workbench/settings", view.HTMLFragment, projecthttp.WorkbenchSettingsPanel)
	router.POST("/workbench/seo-score-panel", view.HTMLFragment, projecthttp.WorkbenchSeoScorePanel)
	router.GET("/editor", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		meta, _ := json.Marshal(gin.H{"pageId": "articlelist-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": gin.H{"type": "page", "save": gin.H{"path": "/api/page/draft/save"}, "saveBody": gin.H{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "文章列表验收", "pageId": "articlelist-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	router.POST("/publish", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "articlelist-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
		c.Status(204)
	})
	router.GET("/published", func(c *gin.Context) {
		resolved, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		c.Data(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	defer server.Close()
	base = server.URL
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/articlelist_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("文章列表综合浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "ARTICLELIST-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}

type articleListPolishSource struct{ Base string }

func (s articleListPolishSource) ResolveCollection(_ context.Context, _ string, filter map[string]string) ([]map[string]any, error) {
	if filter["category"] == "empty" {
		return nil, nil
	}
	items := []map[string]any{}
	for i := 1; i <= 5; i++ {
		items = append(items, map[string]any{"id": fmt.Sprintf("article-%d", i), "slug": fmt.Sprintf("post-%d", i), "title": fmt.Sprintf("第%d篇 文章列表长标题响应式与真实阅读路径", i), "excerpt": "文章摘要用于验证显示开关、长内容排版和三端一致性。", "category": "产品观察", "featuredImage": s.Base + "/media/one.svg"})
	}
	return items, nil
}

var _ core.CollectionResolver = articleListPolishSource{}
