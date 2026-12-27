package workbenchhttp

import (
	"context"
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

// TestEditorContainerPolishBrowser 使用真实工作台与编译器，草稿和发布产物仅存在于本次测试进程。
func TestEditorContainerPolishBrowser(t *testing.T) {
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
	uiSources := make(map[string]string, len(builder.UIAssetFiles()))
	for _, name := range builder.UIAssetFiles() {
		source, e := templates.StaticJS("ui/" + name)
		if e != nil {
			t.Fatal(e)
		}
		uiSources[name] = source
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"flexcase","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":{"desktop":"row","tablet":"row-reverse","mobile":"column"},"gap":{"desktop":"24px","tablet":"16px","mobile":"8px"},"justify":{"desktop":"space-between","tablet":"center","mobile":"flex-start"},"align":{"desktop":"center","tablet":"flex-end","mobile":"stretch"}}}},"children":[{"id":"f1","type":"core.container","props":{"tag":"div","advanced":{"width":{"desktop":"80px"},"minHeight":{"desktop":"48px"},"backgroundColor":{"desktop":"#dbeafe"}}},"children":[{"id":"f1text","type":"core.text","props":{"mode":"plaintext","text":"f1"}}]},{"id":"f2","type":"core.container","props":{"tag":"div","advanced":{"width":{"desktop":"80px"},"minHeight":{"desktop":"48px"},"backgroundColor":{"desktop":"#dcfce7"}}},"children":[{"id":"f2text","type":"core.text","props":{"mode":"plaintext","text":"f2"}}]},{"id":"f3","type":"core.container","props":{"tag":"div","advanced":{"width":{"desktop":"80px"},"minHeight":{"desktop":"48px"},"backgroundColor":{"desktop":"#fef3c7"}}},"children":[{"id":"f3text","type":"core.text","props":{"mode":"plaintext","text":"f3"}}]}]},{"id":"gridcase","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":3,"tablet":2,"mobile":1},"columnGap":{"desktop":"24px","tablet":"16px","mobile":"8px"},"rowGap":{"desktop":"20px","tablet":"12px","mobile":"6px"}}}},"children":[{"id":"g1","type":"core.container","props":{"tag":"div","advanced":{"width":{"desktop":"80px"},"minHeight":{"desktop":"48px"},"backgroundColor":{"desktop":"#dbeafe"}}},"children":[{"id":"g1text","type":"core.text","props":{"mode":"plaintext","text":"g1"}}]},{"id":"g2","type":"core.container","props":{"tag":"div","advanced":{"width":{"desktop":"80px"},"minHeight":{"desktop":"48px"},"backgroundColor":{"desktop":"#dcfce7"}}},"children":[{"id":"g2text","type":"core.text","props":{"mode":"plaintext","text":"g2"}}]},{"id":"g3","type":"core.container","props":{"tag":"div","advanced":{"width":{"desktop":"80px"},"minHeight":{"desktop":"48px"},"backgroundColor":{"desktop":"#fef3c7"}}},"children":[{"id":"g3text","type":"core.text","props":{"mode":"plaintext","text":"g3"}}]}]},{"id":"longcase","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":{"desktop":"row"},"gap":{"desktop":"16px"}}}},"children":[{"id":"longchild","type":"core.container","props":{"tag":"div","advanced":{"minWidth":{"desktop":"0"},"width":{"desktop":"100%"}}},"children":[{"id":"longtext","type":"core.text","props":{"mode":"plaintext","text":"长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，长内容用于验证正常流内容换行与最小宽度，"}}]}]},{"id":"outer","type":"core.container","props":{"tag":"div","visual":{"bgType":{"desktop":"image","tablet":"none","mobile":"slides"},"bgImage":{"desktop":"BASE/red.svg"},"bgSlides":{"mobile":["BASE/red.svg","BASE/blue.svg"]}},"advanced":{"minHeight":{"desktop":"220px"}}},"children":[{"id":"inner","type":"core.container","props":{"tag":"div","visual":{"bgType":{"desktop":"slides","tablet":"slides","mobile":"image"},"bgSlides":{"desktop":["BASE/blue.svg","BASE/red.svg","BASE/blue.svg"],"tablet":["BASE/blue.svg","BASE/red.svg","BASE/blue.svg"]},"bgImage":{"mobile":"BASE/blue.svg"}},"advanced":{"minHeight":{"desktop":"180px"}}},"children":[{"id":"label","type":"core.text","props":{"mode":"plaintext","text":"父图子轮播，平板父无背景子轮播，手机父轮播子图"}}]}]},{"id":"reverse","type":"core.container","props":{"tag":"div","visual":{"bgType":{"desktop":"slides","tablet":"slides","mobile":"image"},"bgSlides":{"desktop":["BASE/blue.svg","BASE/red.svg","BASE/blue.svg"],"tablet":["BASE/blue.svg","BASE/red.svg","BASE/blue.svg"]},"bgImage":{"mobile":"BASE/blue.svg"}},"advanced":{"minHeight":{"desktop":"220px"}}},"children":[{"id":"reverseinner","type":"core.container","props":{"tag":"div","visual":{"bgType":{"desktop":"image","tablet":"none","mobile":"slides"},"bgImage":{"desktop":"BASE/red.svg"},"bgSlides":{"mobile":["BASE/red.svg","BASE/blue.svg"]}},"advanced":{"minHeight":{"desktop":"180px"}}},"children":[{"id":"labeltwo","type":"core.text","props":{"mode":"plaintext","text":"父轮播子图的反向组合"}}]}]},{"id":"slidesparent","type":"core.container","props":{"tag":"div","visual":{"bgType":{"desktop":"slides"},"bgSlides":{"desktop":["BASE/red.svg","BASE/blue.svg"]},"bgSlideInterval":"2"},"advanced":{"minHeight":{"desktop":"220px"}}},"children":[{"id":"slideschild","type":"core.container","props":{"tag":"div","visual":{"bgType":{"desktop":"slides"},"bgSlides":{"desktop":["BASE/blue.svg","BASE/red.svg","BASE/blue.svg"]},"bgSlideInterval":"4"},"advanced":{"minHeight":{"desktop":"180px"}}},"children":[{"id":"slidetext","type":"core.text","props":{"mode":"plaintext","text":"父2张×2秒，子3张×4秒"}}]}]},{"id":"attachparent","type":"core.container","props":{"tag":"div","visual":{"bgType":{"desktop":"image"},"bgImage":{"desktop":"BASE/red.svg"},"bgAttachment":"fixed","bgSize":"cover"},"styleEx":{"overlay":"rgba(0,0,0,0.25)"},"advanced":{"minHeight":{"desktop":"220px"}}},"children":[{"id":"attachchild","type":"core.container","props":{"tag":"div","visual":{"bgType":{"desktop":"image"},"bgImage":{"desktop":"BASE/blue.svg"},"bgAttachment":"scroll","bgSize":"contain"},"styleEx":{"overlay":"rgba(0,255,0,0.15)"},"advanced":{"minHeight":{"desktop":"140px"}}},"children":[{"id":"attachlabel","type":"core.text","props":{"mode":"plaintext","text":"父fixed红图/黑遮罩；子scroll蓝图/绿遮罩"}}]}]},{"id":"openleft","type":"core.button","props":{"text":"打开left抽屉","action":"modal","value":"sky-drawer-drawerleft"}},{"id":"drawerleft","type":"core.container","props":{"tag":"div","drawer":{"enabled":true,"side":"left","overlay":true,"triggerId":"openleft"},"layout":{"engine":"flex","flex":{"direction":{"desktop":"column"},"gap":{"desktop":"16px"}}}},"children":[{"id":"drawertextleft","type":"core.text","props":{"mode":"plaintext","text":"抽屉内容 left"}},{"id":"insideleft","type":"core.button","props":{"text":"抽屉内链接","action":"anchor","value":"target"}}]},{"id":"openright","type":"core.button","props":{"text":"打开right抽屉","action":"modal","value":"sky-drawer-drawerright"}},{"id":"drawerright","type":"core.container","props":{"tag":"div","drawer":{"enabled":true,"side":"right","overlay":true,"triggerId":"openright"},"layout":{"engine":"flex","flex":{"direction":{"desktop":"column"},"gap":{"desktop":"16px"}}}},"children":[{"id":"drawertextright","type":"core.text","props":{"mode":"plaintext","text":"抽屉内容 right"}},{"id":"insideright","type":"core.button","props":{"text":"抽屉内链接","action":"anchor","value":"target"}}]},{"id":"openbottom","type":"core.button","props":{"text":"打开bottom抽屉","action":"modal","value":"sky-drawer-drawerbottom"}},{"id":"drawerbottom","type":"core.container","props":{"tag":"div","drawer":{"enabled":true,"side":"bottom","overlay":true,"triggerId":"openbottom"},"layout":{"engine":"flex","flex":{"direction":{"desktop":"column"},"gap":{"desktop":"16px"}}}},"children":[{"id":"drawertextbottom","type":"core.text","props":{"mode":"plaintext","text":"抽屉内容 bottom"}},{"id":"insidebottom","type":"core.button","props":{"text":"抽屉内链接","action":"anchor","value":"target"}}]}]}`)
	base := ""
	var compileCalls, publishedGETs atomic.Int64
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		compileCalls.Add(1)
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
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/red.svg", func(c *web.Ctx) {
		c.Bytes(200, "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="400" height="200"><rect width="400" height="200" fill="red"/></svg>`))
	})
	router.GET("/blue.svg", func(c *web.Ctx) {
		c.Bytes(200, "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="400" height="200"><rect width="400" height="200" fill="blue"/></svg>`))
	})
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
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
	router.GET("/fixture/layout", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", []byte(markup))
	})
	router.GET("/editor", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		meta, _ := json.Marshal(map[string]any{"pageId": "container-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "容器验收", "pageId": "container-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	router.POST("/fixture/publish", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		markup, e := compile(raw, builder.CompileModePublish)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "container-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
		before := compileCalls.Load()
		defer func() {
			if compileCalls.Load() != before {
				t.Error("静态 GET 触发了即时编译")
			}
			publishedGETs.Add(1)
		}()
		resolved, _, e := active.ActiveArtifact(store, "/published")
		if e != nil {
			c.String(404, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	})
	server := httptest.NewServer(router)
	defer server.Close()
	base = server.URL
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/container_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("容器综合浏览器验收失败: %v", e)
	}
	if publishedGETs.Load() < 3 {
		t.Fatalf("静态 GET 覆盖不足: %d", publishedGETs.Load())
	}
	t.Logf("静态产物 GET 次数=%d；每次编译调用增量=0", publishedGETs.Load())
	if !strings.Contains(string(out), "CONTAINER-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
