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

// TestEditorQuotePolishBrowser 使用正式工作台和编译器，草稿及产物仅保留在隔离夹具内。
func TestEditorQuotePolishBrowser(t *testing.T) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"quote","type":"core.quote","props":{"text":"<p>简单引用</p>","author":"初始作者","source":"/target?from=quote#source"}}]}`)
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
	put := func(raw []byte, target string, mode builder.CompileMode) error {
		markup, e := compile(raw, mode)
		if e != nil {
			return e
		}
		art, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "quote-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: target})
		if e != nil {
			return e
		}
		locator, e := store.PutArtifact(art)
		if e != nil {
			return e
		}
		return active.Activate(target, locator)
	}
	router := newInspectorRouter(t)
	router.Use(func(c *gin.Context) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *gin.Context) { c.Status(204) })
	router.GET("/target", func(c *gin.Context) { c.String(200, "引用出处到达") })
	router.GET("/api/media/list", func(c *gin.Context) { c.JSON(200, gin.H{"code": 200, "data": gin.H{"list": []any{}, "total": 0}}) })
	router.POST("/workbench/outline", (&Handle{}).OutlineTree)
	router.POST("/workbench/settings", view.HTMLFragment, projecthttp.WorkbenchSettingsPanel)
	router.POST("/workbench/seo-score-panel", view.HTMLFragment, projecthttp.WorkbenchSeoScorePanel)
	router.GET("/editor", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(gin.H{"pageId": "quote-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": gin.H{"type": "page", "save": gin.H{"path": "/api/page/draft/save"}, "saveBody": gin.H{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "引用验收", "pageId": "quote-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	router.POST("/fixture/reset", func(c *gin.Context) {
		mu.Lock()
		defer mu.Unlock()
		saved = append([]byte(nil), initial...)
		version++
		c.Status(204)
	})
	router.POST("/fixture/publish", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		if e := put(raw, "/published", builder.CompileModePublish); e != nil {
			c.String(500, "%s", e)
			return
		}
		c.Status(204)
	})
	readArtifact := func(c *gin.Context, target string) {
		before := compileCount.Load()
		resolved, _, e := active.ActiveArtifact(store, target)
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.Header("X-Compile-Delta", fmt.Sprint(compileCount.Load()-before))
		c.Data(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	}
	router.GET("/published", func(c *gin.Context) { readArtifact(c, "/published") })
	router.GET("/fixture/layout", func(c *gin.Context) { readArtifact(c, "/layout/"+c.Query("mode")+"/"+c.Query("case")) })
	cases := map[string]map[string]any{
		"normal":    {"text": "<p>普通引用，保留清晰的正文与作者。</p>", "author": "原文作者", "source": "/target?from=quote#source"},
		"maxsource": {"text": "合法出处上限。", "author": "出处作者", "source": "/target?from=" + strings.Repeat("s", 500-len("/target?from=#source")) + "#source"},
		"word":      {"text": strings.Repeat("W", 1000), "author": "作者"},
		"author":    {"text": "合法作者长词。", "author": strings.Repeat("W", 100), "source": "/target?from=quote#source"},
		"chinese":   {"text": "<p>" + strings.Repeat("引用中文应自然换行。", 60) + "</p>", "author": strings.Repeat("张", 100), "align": "center"},
		"rich": {"text": `<p><strong>强调</strong>、<em>斜体</em>、<a href="/target?from=rich#source" target="_blank" rel="noopener noreferrer">阅读原文</a></p><details><summary>展开引用背景</summary><p>引用背景</p></details><pre>原样  代码
下一行</pre><table><caption>引用数据</caption><tr><th>名称</th><th>状态</th></tr><tr><td>中文</td><td>完成</td></tr></table>`, "author": "原文作者", "source": "/target?from=quote#source"},
		"pre":        {"text": "<pre>" + strings.Repeat("W", 500) + "</pre>", "author": "作者"},
		"sourceonly": {"text": "只填写出处。", "author": "", "source": "/target"},
		"hidden":     {"text": "隐藏引用", "author": "隐藏作者", "source": "/target", "advanced": map[string]any{"width": map[string]any{"desktop": "100%", "tablet": "100%", "mobile": "100%"}}},
		"locked":     {"text": "锁定引用", "author": "锁定作者", "source": "/target"},
	}
	for name, props := range cases {
		node := map[string]any{"id": "quote", "type": "core.quote", "props": props, "hidden": name == "hidden", "locked": name == "locked"}
		raw, e := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": []any{map[string]any{"id": "body", "type": "core.container", "props": map[string]any{}, "children": []any{node}}}})
		if e != nil {
			t.Fatal(e)
		}
		for _, mode := range []struct {
			name  string
			value builder.CompileMode
		}{{"preview", builder.CompileModePreview}, {"publish", builder.CompileModePublish}} {
			if e := put(raw, "/layout/"+mode.name+"/"+name, mode.value); e != nil {
				t.Fatal(e)
			}
		}
	}
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 240*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/quote_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("引用完整浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "QUOTE-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
