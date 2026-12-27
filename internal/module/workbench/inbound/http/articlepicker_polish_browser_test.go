package workbenchhttp

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	_ "go_wp/internal/builder/extensions/productlist"
	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	_ "go_wp/pkg/builder/components/articlelist"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

const articlePickerInitial = "11111111-1111-4111-8111-111111111111"
const articlePickerLatest = "22222222-2222-4222-8222-222222222222"

var pickerProducts = []map[string]any{
	{"id": articlePickerInitial, "name": "青瓷杯", "sku": "TEA-101", "slug": "cup", "defaultImage": "", "url": "/cup", "priceRange": "20"},
	{"id": articlePickerLatest, "name": "白瓷壶", "sku": "TEA-102", "slug": "pot", "defaultImage": "", "url": "/pot", "priceRange": "50"},
	{"id": "33333333-3333-4333-8333-333333333333", "name": "青瓷杯", "sku": "", "slug": "cup-alt", "defaultImage": "", "url": "/cup-alt", "priceRange": "22"},
}

type articlePickerPolishSource struct{}

func (articlePickerPolishSource) ResolveCollection(_ context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	if source == "content:product" {
		var rows []map[string]any
		ids := strings.Split(filter["ids"], ",")
		for _, item := range pickerProducts {
			if filter["ids"] == "" || slices.Contains(ids, item["id"].(string)) {
				rows = append(rows, item)
			}
		}
		return rows, nil
	}
	return []map[string]any{
		{"id": articlePickerInitial, "title": "已选旧文章标题", "slug": "original", "excerpt": "原始文章摘要"},
		{"id": articlePickerLatest, "title": "最新搜索文章标题", "slug": "latest", "excerpt": "最新文章摘要"},
	}, nil
}

// TestEditorArticlePickerPolishBrowser 使用独立 HTTP 闸门控制真实宿主请求乱序，不触碰运行中的工作台。
func TestEditorArticlePickerPolishBrowser(t *testing.T) {
	testListPickerBrowser(t, false)
}

func TestEditorProductPickerPolishBrowser(t *testing.T) {
	testListPickerBrowser(t, true)
}

func testListPickerBrowser(t *testing.T, products bool) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"articles","type":"core.articleList","props":{"collectionSource":"content:article","pickedIds":"11111111-1111-4111-8111-111111111111","showImage":"off","showExcerpt":"on"}},{"id":"other","type":"core.heading","props":{"text":"独立列表选择器验收"}}]}`)
	script, marker := "../fixtures/articlepicker_polish_browser.cjs", "ARTICLEPICKER-POLISH-OK"
	if products {
		script, marker = "../fixtures/productpicker_polish_browser.cjs", "PRODUCTPICKER-POLISH-OK"
		saved = []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"products","type":"core.productList","props":{"dataMode":"collection","collectionSource":"content:product","staticItems":[{"title":"手填商品"}],"collectionLimit":3,"orderBy":"newest","filterFromArchive":"on","pageSize":16,"page":1}},{"id":"articles","type":"core.articleList","props":{"dataMode":"collection","collectionSource":"content:article","staticItems":[{"title":"手填文章"}]}}]}`)
	}
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		cp, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithUIStyle(templates.UICSS()), builder.WithUISources(sources), builder.WithCollectionResolver(articlePickerPolishSource{}))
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
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/media/category/tree", func(c *web.Ctx) { c.JSON(200, map[string]any{"code": 200, "message": "", "data": []any{}}) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{}, "total": 0}})
	})
	router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
	view.InstallOnRouter(router)
	router.GET("/api/content/collections", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"collections": []any{}}})
	})
	router.POST("/workbench/preview/node", (&Handle{collection: articlePickerPolishSource{}}).NodePreview).JSON()
	router.Group("").Fragment().POST("/workbench/settings", projecthttp.WorkbenchSettingsPanel)
	router.Group("").Fragment().POST("/workbench/seo-score-panel", projecthttp.WorkbenchSeoScorePanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.POST("/workbench/product-search", func(c *web.Ctx) {
		type query struct {
			Q   string   `json:"q"`
			IDs []string `json:"ids"`
		}
		q, e := binding.JSON[query](c)
		if e != nil || len(q.IDs) > 50 {
			c.WriteHeader(400)
			return
		}
		rows := []map[string]any{}
		for _, item := range pickerProducts {
			if len(q.IDs) > 0 {
				if !slices.Contains(q.IDs, item["id"].(string)) {
					continue
				}
			} else if !strings.Contains(item["name"].(string), q.Q) && !strings.Contains(item["sku"].(string), q.Q) {
				continue
			}
			rows = append(rows, item)
		}
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": rows})
	})
	router.POST("/workbench/article-search", func(c *web.Ctx) {
		type query struct {
			Q   string   `json:"q"`
			IDs []string `json:"ids"`
		}
		q, e := binding.JSON[query](c)
		if e != nil {
			c.WriteHeader(400)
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
		case <-c.Request().Context().Done():
			return
		}
		if q.Q == "error" {
			c.JSON(503, map[string]any{"code": 503, "message": "搜索暂时失败"})
			mu.Lock()
			r.Done = true
			mu.Unlock()
			return
		}
		rows := []map[string]any{}
		if len(q.IDs) > 0 {
			for _, id := range q.IDs {
				title, slug := "已选旧文章标题", "original"
				if id == articlePickerLatest {
					title, slug = "最新搜索文章标题", "latest"
				}
				rows = append(rows, map[string]any{"id": id, "title": title, "updatedAt": nil, "slug": slug})
			}
		} else if q.Q == "long" {
			rows = append(rows, map[string]any{"id": "44444444-4444-4444-8444-444444444444", "title": strings.Repeat("长标题边界", 30), "updatedAt": nil, "slug": "long-title"})
		} else if q.Q == "latest" {
			rows = append(rows, map[string]any{"id": articlePickerLatest, "title": "最新搜索文章标题", "updatedAt": nil, "slug": "latest"})
		} else if q.Q != "empty" {
			rows = append(rows, map[string]any{"id": "33333333-3333-4333-8333-333333333333", "title": "默认候选文章", "updatedAt": nil, "slug": "default"})
		}
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": rows})
		mu.Lock()
		r.Done = true
		mu.Unlock()
	})
	router.POST("/fixture/auto", func(c *web.Ctx) { mu.Lock(); autoDefault = true; mu.Unlock(); c.WriteHeader(204) })
	router.GET("/fixture/requests", func(c *web.Ctx) { mu.Lock(); defer mu.Unlock(); c.JSON(200, requests) })
	router.POST("/fixture/release/:id", func(c *web.Ctx) {
		id, _ := strconv.Atoi(c.Param("id"))
		mu.Lock()
		defer mu.Unlock()
		if id < 1 || id > len(requests) {
			c.WriteHeader(404)
			return
		}
		select {
		case <-requests[id-1].release:
		default:
			close(requests[id-1].release)
		}
		c.WriteHeader(204)
	})
	router.GET("/editor", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(map[string]any{"pageId": "articlepicker-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "列表选择器验收", "pageId": "articlepicker-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	router.POST("/fixture/publish", func(c *web.Ctx) {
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
		c.WriteHeader(204)
	})
	router.GET("/published", func(c *web.Ctx) {
		artifact, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", artifact.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", script, server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("列表选择器浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), marker) {
		t.Fatal("浏览器未完成全部断言")
	}
}
