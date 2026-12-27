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

	"go_wp/internal/builder/publish"
	projectcontract "go_wp/internal/module/project/contract"
	projecthttp "go_wp/internal/module/project/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/seo"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type languagesPolishProject struct{ projectcontract.ProjectService }

func (languagesPolishProject) Detail(_ context.Context, req *projectcontract.DetailReq) (*projectcontract.ProjectResp, error) {
	return &projectcontract.ProjectResp{ID: req.ID, Name: "多语验收"}, nil
}

func (languagesPolishProject) EnabledLangs(context.Context, string) ([]string, error) {
	return []string{"zh-CN", "en-US"}, nil
}
func (languagesPolishProject) DefaultLocale(context.Context, string) (string, error) {
	return "zh-CN", nil
}
func (languagesPolishProject) SiteLangURLMode(context.Context, string) (string, error) {
	return string(i18n.SiteLangURLModeAllPrefix), nil
}

// TestEditorLanguagesPolishBrowser 只在隔离宿主保存草稿，访客 GET 仅回读真实发布产物。
func TestEditorLanguagesPolishBrowser(t *testing.T) {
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
	project := languagesPolishProject{}
	inputs, err := pipeline.ResolveSiteLangInputs(t.Context(), project, "languages-polish", pipeline.LangFallbackForbidden)
	if err != nil {
		t.Fatal(err)
	}
	rule := pipeline.LangURLRuleOf(i18n.SiteLangURLModeAllPrefix, inputs.DefaultLang)
	paths := map[string]string{}
	saved := map[string][]byte{}
	versions := map[string]int{}
	for _, lang := range inputs.SiteLangs {
		route, e := pipeline.SitePath(rule, lang, "/about")
		if e != nil {
			t.Fatal(e)
		}
		paths[lang] = seo.CanonicalPublicPath(route)
		text := "这是正式中文页面"
		if lang == "en-US" {
			text = "This is the published English page"
		}
		saved[lang] = []byte(fmt.Sprintf(`{"settings":{"layout":{"mode":"full"},"seo":{"title":%q}},"root":[{"id":"languages","type":"core.languages","props":{"orientation":"horizontal","gap":"16px"}},{"id":"content","type":"core.text","props":{"text":%q}}]}`, text, text))
		versions[lang] = 1
	}
	var mu sync.Mutex
	var compilations atomic.Int64
	dir := t.TempDir()
	store := &publish.LocalStore{Root: dir}
	active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
	compile := func(raw []byte, lang string, mode builder.CompileMode) (string, error) {
		page, e := builder.ParsePage(raw)
		if e != nil {
			return "", e
		}
		plan := pipeline.PlanOfSiteLangInputs(inputs)
		opts, e := pipeline.SiteCompileOptions(pipeline.SiteCompilePorts{Project: project, RoutePublished: func(path string) bool { _, _, err := active.ActiveArtifact(store, path); return err == nil }}, pipeline.SiteCompileParams{Ctx: t.Context(), ProjectID: "languages-polish", Lang: lang, LogicalPath: "/about", CurrentPath: paths[lang], TargetLangs: inputs.SiteLangs, Plan: &plan})
		if e != nil {
			return "", e
		}
		opts = append(opts, pipeline.LocaleCompileOptions(lang)...)
		opts = append(opts, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithEnhanceSource(enhance), builder.WithUIStyle(templates.UICSS()), builder.WithUISources(sources))
		compilations.Add(1)
		cp, e := builder.Compile(page, opts...)
		if e != nil {
			return "", e
		}
		return builder.RenderDocument(cp)
	}
	publishSaved := func() error {
		for _, lang := range inputs.SiteLangs {
			mu.Lock()
			raw := append([]byte(nil), saved[lang]...)
			mu.Unlock()
			markup, e := compile(raw, lang, builder.CompileModePublish)
			if e != nil {
				return e
			}
			a, e := publish.NewArtifact([]byte(markup), &publish.Manifest{SourceID: "languages-polish", SourceType: "page", Lang: lang, CanonicalPath: paths[lang]})
			if e != nil {
				return e
			}
			locator, e := store.PutArtifact(a)
			if e != nil {
				return e
			}
			if e = active.Activate(paths[lang], locator); e != nil {
				return e
			}
			resolved, _, e := active.ActiveArtifact(store, paths[lang])
			if e != nil {
				return e
			}
			if len(resolved.Entries["index.html"]) == 0 {
				return fmt.Errorf("语言 %s 缺少静态首页", lang)
			}
		}
		return nil
	}
	router := newInspectorRouter(t)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.StaticFS("/static", assets)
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
	langOf := func(c *web.Ctx) string {
		lang := c.QueryValue("lang")
		if lang == "" {
			lang = "zh-CN"
		}
		if _, ok := paths[lang]; !ok {
			c.AbortWithStatus(400)
			return ""
		}
		return lang
	}
	router.GET("/editor", func(c *web.Ctx) {
		lang := langOf(c)
		if lang == "" {
			return
		}
		mu.Lock()
		raw := append([]byte(nil), saved[lang]...)
		version := versions[lang]
		mu.Unlock()
		meta, _ := json.Marshal(map[string]any{"pageId": "languages-polish", "projectId": "languages-polish", "version": version, "draftPath": paths[lang], "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save?lang=" + lang}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
		c.HTML(200, "workbench/layout.html", map[string]any{"title": "语言切换验收", "pageId": "languages-polish", "csrf_token": "test", "lang": lang, "jsVer": "test", "previewURL": "/workbench/preview?lang=" + lang, "document": string(raw), "meta": string(meta), "schemas": string(schemaJSON), "isBlock": false, "isTemplate": false, "t": func(_, fallback string) string { return fallback }})
	})
	preview := func(c *web.Ctx) {
		lang := langOf(c)
		if lang == "" {
			return
		}
		raw := []byte(c.PostFormValue("draftDocument"))
		if len(raw) == 0 {
			mu.Lock()
			raw = append([]byte(nil), saved[lang]...)
			mu.Unlock()
		}
		markup, e := compile(raw, lang, builder.CompileModePreview)
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		c.Bytes(200, "text/html; charset=utf-8", []byte(injectEditorBridge(markup, func(_, fallback string) string { return fallback })))
	}
	router.GET("/workbench/preview", preview)
	router.POST("/workbench/preview", preview)
	router.POST("/workbench/preview/node", (&Handle{}).NodePreview).JSON()
	router.POST("/api/page/draft/save", func(c *web.Ctx) {
		lang := langOf(c)
		if lang == "" {
			return
		}
		type input struct {
			DraftDocument   json.RawMessage `json:"draftDocument"`
			ExpectedVersion int             `json:"expectedVersion"`
		}
		req, e := binding.JSON[input](c)
		if e != nil {
			c.WriteHeader(400)
			return
		}
		page, e := builder.ParsePage(req.DraftDocument)
		if e == nil {
			e = builder.ValidatePage(page)
		}
		if e != nil {
			c.String(422, "%s", e)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if req.ExpectedVersion != versions[lang] {
			c.WriteHeader(409)
			return
		}
		saved[lang] = append([]byte(nil), req.DraftDocument...)
		versions[lang]++
		c.JSON(200, map[string]any{"code": 200, "message": "", "data": map[string]any{"draftVersion": versions[lang]}})
	})
	router.POST("/fixture/publish", func(c *web.Ctx) {
		if e := publishSaved(); e != nil {
			c.String(500, "%s", e)
			return
		}
		c.WriteHeader(204)
	})
	router.GET("/fixture/state", func(c *web.Ctx) {
		mu.Lock()
		defer mu.Unlock()
		c.JSON(200, map[string]any{"compilations": compilations.Load(), "paths": paths, "versions": versions})
	})
	for _, lang := range inputs.SiteLangs {
		route := paths[lang]
		router.GET(route, func(c *web.Ctx) {
			resolved, _, e := active.ActiveArtifact(store, route)
			if e != nil {
				c.String(404, "%s", e)
				return
			}
			c.Bytes(200, "text/html; charset=utf-8", resolved.Entries["index.html"])
		})
	}
	if err = publishSaved(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 240*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../fixtures/languages_polish_browser.cjs", server.URL)
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("语言切换浏览器验收失败: %v", err)
	}
	if !strings.Contains(string(out), "LANGUAGES-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
