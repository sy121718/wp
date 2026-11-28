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

// TestEditorWorkflowPolishBrowser 的草稿、发布文件和浏览器均与运行中的工作台隔离。
func TestEditorWorkflowPolishBrowser(t *testing.T) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"formA","type":"core.form","props":{"submitLabel":"提交申请 A","fields":[{"type":"text","name":"name","label":"姓名","value":"张三","required":true}],"advanced":{"workflow":{"rules":[{"trigger":{"type":"submit"},"actions":[{"type":"settext","target":"outputA","value":"申请 A 已提交"}],"once":true}]}}}},{"id":"outputA","type":"core.heading","props":{"text":"等待申请 A"}},{"id":"formB","type":"core.form","props":{"submitLabel":"提交申请 B","fields":[{"type":"text","name":"name","label":"姓名","value":"李四","required":true}],"advanced":{"workflow":{"rules":[{"trigger":{"type":"submit"},"actions":[{"type":"settext","target":"outputB","value":"申请 B 已提交"}]}]}}}},{"id":"outputB","type":"core.heading","props":{"text":"等待申请 B"}}]}`)
	uiSources := make(map[string]string)
	for _, name := range builder.UIAssetFiles() {
		source, e := templates.StaticJS("ui/" + name)
		if e != nil {
			t.Fatal(e)
		}
		uiSources[name] = source
	}
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		cp, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithUISources(uiSources), builder.WithUIStyle(templates.UICSS()))
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	router := newInspectorRouter(t)
	router.Use(func(c *gin.Context) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/favicon.ico", func(c *gin.Context) { c.Status(204) })
	router.GET("/api/media/category/tree", func(c *gin.Context) { c.JSON(200, gin.H{"code": 200, "data": []any{}}) })
	router.GET("/api/media/list", func(c *gin.Context) { c.JSON(200, gin.H{"code": 200, "data": gin.H{"list": []any{}, "total": 0}}) })
	router.POST("/workbench/outline", (&Handle{}).OutlineTree)
	router.POST("/workbench/settings", view.HTMLFragment, projecthttp.WorkbenchSettingsPanel)
	router.POST("/workbench/seo-score-panel", view.HTMLFragment, projecthttp.WorkbenchSeoScorePanel)
	router.GET("/editor", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(gin.H{"pageId": "workflow-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": gin.H{"type": "page", "save": gin.H{"path": "/api/page/draft/save"}, "saveBody": gin.H{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "工作流验收", "pageId": "workflow-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	router.POST("/publish", func(c *gin.Context) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		for _, route := range []string{"/published"} {
			pageRaw := raw
			markup, e := compile(pageRaw, builder.CompileModePublish)
			if e != nil {
				c.String(422, "%s", e)
				return
			}
			a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "workflow-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: route})
			if e != nil {
				c.String(500, "%s", e)
				return
			}
			locator, e := store.PutArtifact(a)
			if e == nil {
				e = active.Activate(route, locator)
			}
			if e != nil {
				c.String(500, "%s", e)
				return
			}
		}
		c.Status(204)
	})
	servePublished := func(c *gin.Context) {
		resolved, _, e := active.ActiveArtifact(store, c.Request.URL.Path)
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		c.Data(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	}
	router.GET("/published", servePublished)
	router.GET("/api/site/user/session", func(c *gin.Context) {
		c.Header("X-CSRF-Token", "visitor-token")
		c.JSON(200, gin.H{"code": 200, "data": gin.H{"authenticated": false, "csrfToken": "visitor-token"}})
	})
	router.POST("/api/site/form/submit", func(c *gin.Context) { c.HTML(200, "fragments/site_form_submitted.html", nil) })
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/workflow_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("工作流浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "WORKFLOW-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
