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
	"testing"
	"time"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	pagedto "go_wp/internal/module/page/dto"
	"go_wp/pkg/builder/components/layoutslot"
	"go_wp/pkg/builder/core"

	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// TestEditorGlobalrefPolishBrowser 的草稿、发布文件和浏览器均与运行中的工作台隔离。
func TestEditorGlobalrefPolishBrowser(t *testing.T) {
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
	saved := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"first","type":"core.globalref","props":{"blockId":"shared","overrides":{"title":{"text":"实例甲"}}}},{"id":"second","type":"core.globalref","props":{"blockId":"shared","overrides":{"title":{"text":"实例乙"}}}},{"id":"plain","type":"core.globalref","props":{"blockId":"shared"}}]}`)
	blocks := globalrefPolishBlocks{
		"shared":    {{ID: "title", Type: "core.heading", Props: json.RawMessage(`{"text":"主块标题","tag":"h2"}`)}},
		"alternate": {{ID: "title", Type: "core.heading", Props: json.RawMessage(`{"text":"替换主块","tag":"h2"}`)}},
		"header":    {{ID: "heading", Type: "core.heading", Props: json.RawMessage(`{"text":"正常页眉","tag":"h2"}`)}},
		layoutslot.StructureTemplateRef("tpl-header"): {{ID: "heading", Type: "core.heading", Props: json.RawMessage(`{"text":"结构模板页眉","tag":"h2"}`)}},
		"empty": {},
	}
	original, _ := json.Marshal(blocks)
	t.Cleanup(func() {
		after, _ := json.Marshal(blocks)
		if string(after) != string(original) {
			t.Error("主块缓存被污染")
		}
	})
	scenario := "block"
	compile := func(raw []byte, mode builder.CompileMode) (string, error) {
		p, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		mu.Lock()
		currentScenario := scenario
		mu.Unlock()
		ref := map[string]string{"block": "header", "template": layoutslot.StructureTemplateRef("tpl-header"), "empty": "empty", "missing": "missing", "missing-template": layoutslot.StructureTemplateRef("missing")}[currentScenario]
		opts := []builder.CompileOption{builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithBlockResolver(blocks), builder.WithStructureSlots(builder.StructureSlot{Slot: builder.SlotHeader, BlockID: ref})}
		if mode == builder.CompileModePreview {
			opts = append(opts, builder.WithCanvasSlotFrames())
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
	router.GET("/favicon.ico", func(c *web.Ctx) { c.WriteHeader(204) })
	router.GET("/api/media/category/tree", func(c *web.Ctx) { c.JSON(200, map[string]any{"code": 200, "message": "", "data": []any{}}) })
	router.GET("/api/media/list", func(c *web.Ctx) {
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"list": []any{}, "total": 0}})
	})
	templateSvc := &globalrefPolishTemplates{document: json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"heading","type":"core.heading","props":{"text":"结构模板页眉"}}]}`)}
	templateHandle := workbenchModeDeps{contentTemplates: templateSvc, blocks: &workbenchBlockStub{}, pages: &workbenchPageStub{page: &pagedto.PageResp{}}}.newHandle()
	view.InstallOnRouter(router)
	router.Group("").Scene(workbenchErrScene).Page().GET("/workbench", templateHandle.Workbench)
	router.GET("/workbench/template/preview", func(c *web.Ctx) {
		markup, e := compile(templateSvc.document, builder.CompileModePreview)
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", []byte(injectEditorBridge(markup, func(_, f string) string { return f })))
	})
	router.POST("/workbench/template/preview", func(c *web.Ctx) {
		markup, e := compile(templateSvc.document, builder.CompileModePreview)
		if e != nil {
			c.String(500, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", []byte(injectEditorBridge(markup, func(_, f string) string { return f })))
	})
	router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
	router.Group("").Fragment().POST("/workbench/settings", projecthttp.WorkbenchSettingsPanel)
	router.Group("").Fragment().POST("/workbench/seo-score-panel", projecthttp.WorkbenchSeoScorePanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	router.GET("/editor", func(c *web.Ctx) {
		if next := c.QueryValue("scenario"); next != "" {
			mu.Lock()
			scenario = next
			mu.Unlock()
		}
		mu.Lock()
		raw := append([]byte(nil), saved...)
		v := version
		mu.Unlock()
		meta, _ := json.Marshal(map[string]any{"pageId": "globalref-polish", "projectId": "proj", "version": v, "draftPath": "/published", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "引用槽位验收", "pageId": "globalref-polish", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }})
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
		req, e := binding.ParseJSON[input](c)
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
		for _, route := range []string{"/published"} {
			pageRaw := raw
			markup, e := compile(pageRaw, builder.CompileModePublish)
			if e != nil {
				c.String(422, "%s", e)
				return
			}
			a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "globalref-polish", SourceType: "page", Lang: "zh-CN", CanonicalPath: route})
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
	ctx, cancel := context.WithTimeout(t.Context(), 240*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/globalref_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatalf("引用槽位浏览器验收失败: %v", e)
	}
	if !strings.Contains(string(out), "GLOBALREF-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}

type globalrefPolishBlocks map[string][]*core.Node

func (b globalrefPolishBlocks) ResolveBlockRoot(id string) ([]*core.Node, error) {
	roots, ok := b[id]
	if !ok {
		return nil, fmt.Errorf("引用不存在")
	}
	return roots, nil
}

func TestGlobalrefSlotFailureFacts(t *testing.T) {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, ref, kind string }{
		{"失效块", "missing", "block"},
		{"失效模板", layoutslot.StructureTemplateRef("missing"), "template"},
		{"空块", "empty", "block"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, err := builder.ParsePage([]byte(`{"settings":{"layout":{"mode":"full"}},"root":[]}`))
			if err != nil {
				t.Fatal(err)
			}
			cp, err := builder.Compile(page, builder.WithContext(context.Background()), builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePreview), builder.WithCanvasSlotFrames(), builder.WithBlockResolver(globalrefPolishBlocks{"empty": {}}), builder.WithStructureSlots(builder.StructureSlot{Slot: builder.SlotHeader, BlockID: tc.ref}))
			if err != nil {
				t.Fatal(err)
			}
			plain, plainErr := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePreview), builder.WithBlockResolver(globalrefPolishBlocks{"empty": {}}), builder.WithStructureSlots(builder.StructureSlot{Slot: builder.SlotHeader, BlockID: tc.ref}))
			if plainErr != nil {
				t.Fatal(plainErr)
			}
			if strings.Contains(plain.HTML, "data-sky-slot-ref-kind") || strings.Contains(plain.HTML, "sky-slot-frame") {
				t.Error("非画布编译新增槽位标记")
			}
			published, publishErr := builder.Compile(page, builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish), builder.WithBlockResolver(globalrefPolishBlocks{"empty": {}}), builder.WithStructureSlots(builder.StructureSlot{Slot: builder.SlotHeader, BlockID: tc.ref}))
			if tc.ref == "empty" {
				if publishErr != nil {
					t.Fatal(publishErr)
				}
				if strings.Contains(published.HTML, "data-sky-slot-ref-kind") {
					t.Error("发布空块新增编辑属性")
				}
			} else if publishErr == nil {
				t.Error("失效引用发布应失败")
			}
			for _, want := range []string{`data-sky-slot="header"`, `data-sky-slot-ref-kind="` + tc.kind + `"`, `data-sky-ref="` + tc.ref + `"`, `data-sky-degrade="ref_`} {
				if !strings.Contains(cp.HTML, want) {
					t.Errorf("缺少 %s，实际 %s", want, cp.HTML)
				}
			}
		})
	}
}

type globalrefPolishTemplates struct {
	contenttemplatecontract.ContentTemplateService
	document json.RawMessage
}

func (s *globalrefPolishTemplates) Get(_ context.Context, r *contenttemplatedto.GetReq) (*contenttemplatedto.TemplateResp, error) {
	if r.ID != "tpl-header" {
		return nil, fmt.Errorf("模板ID错误 %s", r.ID)
	}
	return &contenttemplatedto.TemplateResp{ID: "tpl-header", Name: "结构模板验收", EntityType: contenttemplatecontract.EntityTypeHeader, DraftVersion: 1, DraftDocument: s.document}, nil
}
