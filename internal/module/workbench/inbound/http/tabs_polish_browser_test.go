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

// TestEditorTabsPolishBrowser 使用真实工作台与编译器，草稿和发布产物仅存在于本次测试进程。
func TestEditorTabsPolishBrowser(t *testing.T) {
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
	saved := tabsPolishDocument(t, "editor", "")
	base := ""
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		cp, e := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithProjectID("tabs-project"), builder.WithCurrentPath("/published"), builder.WithFormRecorder((&publish.Manifest{SourceID: "tabs-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"}).FormRecorder()))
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
		raw := tabsPolishDocument(t, "matrix", c.Query("only"))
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
		meta, _ := json.Marshal(gin.H{"pageId": "tabs-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": gin.H{"type": "page", "save": gin.H{"path": "/api/page/draft/save"}, "saveBody": gin.H{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "页签验收", "pageId": "tabs-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "tabs-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
	cmd := exec.CommandContext(ctx, "node", "../fixtures/tabs_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("页签综合浏览器验收失败: %v", e)
	}
	marker := "TABS-POLISH-OK"
	if os.Getenv("GOWP_TABS_LAYOUT_ONLY") == "1" {
		marker = "TABS-LAYOUT-OK"
	}
	if !strings.Contains(string(out), marker) {
		t.Fatalf("浏览器未完成断言 %s", marker)
	}
}

// tabsPolishDocument 的所有页面均由正式组件 AST 编译，独立实例作为样式对照。
func tabsPolishDocument(t *testing.T, mode, only string) []byte {
	t.Helper()
	text := func(id, label string) map[string]any {
		return map[string]any{"id": id, "type": "core.text", "props": map[string]any{"text": label}}
	}
	roots := []any{}
	for _, spec := range []struct {
		key          string
		outer, inner bool
	}{{"hh", false, false}, {"hv", false, true}, {"vh", true, false}, {"vv", true, true}} {
		if mode == "editor" && spec.key != "vv" {
			continue
		}
		prefix := spec.key
		form := map[string]any{"id": prefix + "-form", "type": "core.form", "props": map[string]any{"fields": []any{map[string]any{"type": "text", "name": "contact", "label": "联系姓名"}}, "submitLabel": "发送"}}
		inner := map[string]any{"id": prefix + "-inner", "type": "core.tabs", "props": map[string]any{"tabs": []any{map[string]any{"label": "内部甲"}, map[string]any{"label": "内部乙"}}, "vertical": spec.inner, "navAlign": "right", "activeColor": "#166534", "borderColor": "#0f766e"}, "children": []any{form, text(prefix+"-inner-second", "内部第二面板")}}
		outer := map[string]any{"id": prefix + "-outer", "type": "core.tabs", "props": map[string]any{"tabs": []any{map[string]any{"label": "外部甲"}, map[string]any{"label": "外部乙"}}, "vertical": spec.outer, "navAlign": "center", "activeColor": "#9f1239", "borderColor": "#b45309"}, "children": []any{inner, text(prefix+"-outer-second", "外部第二面板")}}
		if only == prefix+"-inner" {
			roots = []any{inner}
			break
		}
		if only == prefix+"-form" {
			roots = []any{form}
			break
		}
		roots = append(roots, outer)
		if mode == "editor" {
			break
		}
	}
	raw, err := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": roots})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
