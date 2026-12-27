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

// TestEditorInfoboxPolishBrowser 的草稿、发布文件和浏览器均与运行中的工作台隔离。
func TestEditorInfoboxPolishBrowser(t *testing.T) {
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
	base := ""
	var compilations atomic.Int64
	saved := infoboxPolishDocument(t, "editor")
	compile := func(raw []byte, mode builder.CompileMode, compact bool) (string, error) {
		compilations.Add(1)
		raw = []byte(strings.ReplaceAll(string(raw), "BASE", base))
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		opts := []builder.CompileOption{builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance)}
		if compact {
			opts = append(opts, builder.WithThemeSettings(&builder.ThemeSettings{Surface: builder.ThemeSurface{Density: "compact"}}))
		}
		cp, e := builder.Compile(p, opts...)
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	router := newInspectorRouter(t)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
	router.GET("/fixture/compile-count", func(c *web.Ctx) { c.JSON(200, map[string]any{"count": compilations.Load()}) })
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/media/category/tree", func(c *web.Ctx) { c.JSON(200, map[string]any{"code": 200, "message": "", "data": []any{}}) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{map[string]any{"id": "card-image", "url": base + "/image.svg?picked=1", "mime_type": "image/svg+xml", "file_name": "card-picked.svg"}}, "total": 1}})
	})
	router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
	view.InstallOnRouter(router)
	router.Group("").Fragment().POST("/workbench/settings", projecthttp.WorkbenchSettingsPanel)
	router.Group("").Fragment().POST("/workbench/seo-score-panel", projecthttp.WorkbenchSeoScorePanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.GET("/image.svg", func(c *web.Ctx) {
		c.Bytes(200, "image/svg+xml", []byte("<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"1200\" height=\"600\"><rect width=\"1200\" height=\"600\" fill=\"#91a9b1\"/></svg>"))
	})
	router.GET("/fixture/layout", func(c *web.Ctx) {
		raw := infoboxPolishDocument(t, c.QueryValue("mode"))
		mode := c.QueryValue("compileMode")
		if mode == "" {
			mode = "publish"
		}
		markup, e := compile(raw, builder.CompileMode(mode), false)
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
		meta, _ := json.Marshal(map[string]any{"pageId": "infobox-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "信息框验收", "pageId": "infobox-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
	})
	preview := func(c *web.Ctx) {
		raw := []byte(c.PostFormValue("draftDocument"))
		if len(raw) == 0 {
			mu.Lock()
			raw = append([]byte(nil), saved...)
			mu.Unlock()
		}
		markup, e := compile(raw, builder.CompileModePreview, false)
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
	router.POST("/publish", func(c *web.Ctx) {
		mu.Lock()
		raw := append([]byte(nil), saved...)
		mu.Unlock()
		markup, e := compile(raw, builder.CompileModePublish, false)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "infobox-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/published"})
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
		c.WriteHeader(204)
	})
	servePublished := func(c *web.Ctx) {
		resolved, _, e := active.ActiveArtifact(store, c.Request().URL.Path)
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
	}
	router.GET("/published", servePublished)
	server := httptest.NewServer(router)
	defer server.Close()
	base = server.URL
	saved = []byte(strings.ReplaceAll(string(saved), "BASE", base))
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/infobox_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("信息框浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "INFOBOX-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
func infoboxPolishDocument(t *testing.T, mode string) []byte {
	t.Helper()
	info := func(id string, props map[string]any) map[string]any {
		return map[string]any{"id": id, "type": "core.infobox", "props": props}
	}
	roots := []any{}
	for _, tag := range []string{"h2", "h3", "h4", "div"} {
		roots = append(roots, info(tag, map[string]any{"title": "信息框标题 " + tag, "titleTag": tag, "text": "<p>正文说明</p>", "icon": "shield"}))
	}
	roots = append(roots,
		info("whole", map[string]any{"title": "整卡主链接", "text": "<p>阅读<a href='#inner-target'>正文独立链接</a>继续说明</p><details><summary>展开详情</summary><p>折叠正文</p></details>", "link": "#outer-target", "padding": "24px", "radius": "12px"}),
		info("button", map[string]any{"title": "按钮链接", "text": "<p>阅读<a href='#inner-target'>正文独立链接</a></p>", "link": "#button-target", "label": "查看详情"}),
		info("token", map[string]any{"title": strings.Repeat("W", 180), "subtitle": strings.Repeat("S", 180), "text": "<p>" + strings.Repeat("B", 900) + "</p>", "label": strings.Repeat("L", 90), "link": "#button-target", "radius": "12px"}),
		info("chinese", map[string]any{"title": strings.Repeat("中文长标题可读", 16), "text": "<p>" + strings.Repeat("中文正文完整呈现。", 60) + "</p>", "icon": ""}),
		info("media", map[string]any{"title": "媒体优先图标", "mediaImage": "BASE/image.svg", "mediaAlt": "服务示意图", "icon": "shield"}),
		info("empty", map[string]any{"title": "", "text": "", "icon": ""}),
		info("subtitle-name", map[string]any{"title": "", "text": "", "icon": "", "subtitle": "副标题导航", "link": "#outer-target"}),
		info("alt-name", map[string]any{"title": "", "text": "", "mediaImage": "BASE/image.svg", "mediaAlt": "替代文本导航", "link": "#outer-target"}),
		info("text-name", map[string]any{"title": "", "text": "<p>正文名称 &amp; 导航</p>", "icon": "", "link": "#outer-target"}))
	if mode == "editor" {
		roots = []any{info("editable", map[string]any{"title": "初始信息框标题", "text": "<p>初始信息框正文</p>", "link": "#outer-target", "icon": "shield"})}
	}
	if strings.HasPrefix(mode, "position-") {
		position := strings.TrimPrefix(mode, "position-")
		advanced := map[string]any{"zIndex": 37, "width": map[string]any{"desktop": "80%"}, "height": map[string]any{"desktop": "240px"}, "padding": map[string]any{"desktop": map[string]any{"top": "19px", "right": "23px", "bottom": "29px", "left": "31px"}}}
		if position != "default" {
			advanced["position"] = map[string]any{"desktop": position}
		} else {
			delete(advanced, "zIndex")
		}
		roots = []any{info("position", map[string]any{"title": "定位整卡", "text": "<p>正文<a href='#inner-target'>独立内链</a></p>", "link": "#outer-target", "advanced": advanced})}
	}
	if mode == "auto-compare" {
		roots = nil
		for _, id := range []string{"auto-whole", "auto-plain"} {
			props := map[string]any{"title": "自然尺寸对照", "icon": "", "text": "<p>正文与<a href='#inner-target'>作者链接</a></p><details><summary>展开自然尺寸</summary><p>展开后正文</p></details>", "advanced": map[string]any{"position": map[string]any{"desktop": "static"}, "padding": map[string]any{"desktop": map[string]any{"top": "19px", "right": "23px", "bottom": "29px", "left": "31px"}}}}
			if id == "auto-whole" {
				props["link"] = "#outer-target"
			}
			roots = append(roots, info(id, props))
		}
	}
	if strings.HasPrefix(mode, "overlap-") {
		layout := strings.TrimPrefix(mode, "overlap-")
		first := info("overlap", map[string]any{"title": "整卡邻接", "text": "<p>正文<a href='#inner-target'>独立内链</a></p>", "link": "#outer-target", "advanced": map[string]any{"position": map[string]any{"desktop": "static"}, "width": map[string]any{"desktop": "80%"}, "height": map[string]any{"desktop": "180px"}, "padding": map[string]any{"desktop": map[string]any{"top": "19px", "right": "23px", "bottom": "29px", "left": "31px"}}}})
		second := info("neighbor", map[string]any{"title": "邻接卡", "text": "", "icon": "", "label": "邻卡链接", "link": "#neighbor-target", "advanced": map[string]any{"position": map[string]any{"desktop": "relative"}, "zIndex": 38, "width": map[string]any{"desktop": "80%"}, "height": map[string]any{"desktop": "100px"}, "margin": map[string]any{"desktop": map[string]any{"top": "-50px", "right": "0px", "bottom": "0px", "left": "0px"}}}})
		roots = []any{first, second}
		if layout != "block" {
			config := map[string]any{"engine": layout}
			if layout == "flex" {
				config["flex"] = map[string]any{"direction": map[string]any{"desktop": "column"}, "align": map[string]any{"desktop": "start"}, "gap": map[string]any{"desktop": "0px"}}
			} else {
				config["grid"] = map[string]any{"columns": map[string]any{"desktop": 1}, "rowGap": map[string]any{"desktop": "0px"}}
			}
			roots = []any{map[string]any{"id": "overlap-host", "type": "core.container", "props": map[string]any{"layout": config}, "children": roots}}
		}
	}
	b, err := json.Marshal(map[string]any{"settings": map[string]any{"layout": map[string]any{"mode": "full"}}, "root": roots})
	if err != nil {
		t.Fatal(err)
	}
	return b
}
