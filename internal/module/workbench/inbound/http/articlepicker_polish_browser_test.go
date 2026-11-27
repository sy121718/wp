package workbenchhttp

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "go_wp/internal/builder/extensions/articlelist"
	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
)

const articlePickerInitial = "11111111-1111-4111-8111-111111111111"
const articlePickerLatest = "22222222-2222-4222-8222-222222222222"

type articlePickerPolishSource struct{}

func (articlePickerPolishSource) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	return []map[string]any{
		{"id": articlePickerInitial, "title": "已选旧文章标题", "slug": "original", "excerpt": "原始文章摘要"},
		{"id": articlePickerLatest, "title": "最新搜索文章标题", "slug": "latest", "excerpt": "最新文章摘要"},
	}, nil
}

// TestEditorArticlePickerPolishBrowser 使用独立 HTTP 闸门控制真实宿主请求乱序，不触碰运行中的工作台。
func TestEditorArticlePickerPolishBrowser(t *testing.T) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article","pickedIds":"11111111-1111-4111-8111-111111111111","showImage":"off","showExcerpt":"on"}},{"id":"other","type":"core.heading","props":{"text":"独立文章选择器验收"}}]}`)
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		cp, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithCollectionResolver(articlePickerPolishSource{}))
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	type request struct {
		ID      int      `json:"id"`
		Q       string   `json:"q"`
		IDs     []string `json:"ids"`
		Done    bool     `json:"done"`
		release chan struct{}
	}
	requests := []*request{}
	autoDefault := false
	router := newInspectorRouter(t)
	router.Use(func(c *gin.Context) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *gin.Context) { c.Status(204) })
	router.GET("/api/media/category/tree", func(c *gin.Context) { c.JSON(200, gin.H{"code": 200, "data": []any{}}) })
	router.GET("/api/media/list", func(c *gin.Context) { c.JSON(200, gin.H{"code": 200, "data": gin.H{"list": []any{}, "total": 0}}) })
	router.POST("/workbench/outline", (&Handle{}).OutlineTree)
	router.POST("/workbench/settings", view.HTMLFragment, projecthttp.WorkbenchSettingsPanel)
	router.POST("/workbench/seo-score-panel", view.HTMLFragment, projecthttp.WorkbenchSeoScorePanel)
	router.POST("/workbench/article-search", func(c *gin.Context) {
		type query struct {
			Q   string   `json:"q"`
			IDs []string `json:"ids"`
		}
		q, e := binding.ParseJSON[query](c)
		if e != nil {
			c.Status(400)
			return
		}
		mu.Lock()
		r := &request{ID: len(requests) + 1, Q: q.Q, IDs: q.IDs, release: make(chan struct{})}
		requests = append(requests, r)
		if autoDefault && q.Q == "" {
			close(r.release)
		}
		mu.Unlock()
		select {
		case <-r.release:
		case <-c.Request.Context().Done():
			return
		}
		if q.Q == "error" {
			c.JSON(503, gin.H{"code": 503, "message": "搜索暂时失败"})
			mu.Lock()
			r.Done = true
			mu.Unlock()
			return
		}
		rows := []gin.H{}
		if len(q.IDs) > 0 {
			for _, id := range q.IDs {
				title, slug := "已选旧文章标题", "original"
				if id == articlePickerLatest {
					title, slug = "最新搜索文章标题", "latest"
				}
				rows = append(rows, gin.H{"id": id, "title": title, "slug": slug})
			}
		} else if q.Q == "long" {
			rows = append(rows, gin.H{"id": "44444444-4444-4444-8444-444444444444", "title": strings.Repeat("长标题边界", 30), "slug": "long-title"})
		} else if q.Q == "latest" {
			rows = append(rows, gin.H{"id": articlePickerLatest, "title": "最新搜索文章标题", "slug": "latest"})
		} else if q.Q != "empty" {
			rows = append(rows, gin.H{"id": "33333333-3333-4333-8333-333333333333", "title": "默认候选文章", "slug": "default"})
		}
		c.JSON(200, gin.H{"code": 200, "data": rows})
		mu.Lock()
		r.Done = true
		mu.Unlock()
	})
	router.POST("/fixture/auto", func(c *gin.Context) { mu.Lock(); autoDefault = true; mu.Unlock(); c.Status(204) })
	router.GET("/fixture/requests", func(c *gin.Context) { mu.Lock(); defer mu.Unlock(); c.JSON(200, requests) })
	router.POST("/fixture/release/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))
		mu.Lock()
		defer mu.Unlock()
		if id < 1 || id > len(requests) {
			c.Status(404)
			return
		}
		select {
		case <-requests[id-1].release:
		default:
			close(requests[id-1].release)
		}
		c.Status(204)
	})
	router.GET("/editor", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(gin.H{"pageId": "articlepicker-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": gin.H{"type": "page", "save": gin.H{"path": "/api/page/draft/save"}, "saveBody": gin.H{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "文章选择器验收", "pageId": "articlepicker-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	router.POST("/fixture/publish", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		artifact, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "articlepicker-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		locator, e := store.PutArtifact(artifact)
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
		artifact, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.Data(200, "text/html; charset=utf-8", artifact.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/articlepicker_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("文章选择器浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "ARTICLEPICKER-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
