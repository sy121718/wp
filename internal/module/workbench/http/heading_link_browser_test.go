package workbenchhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	projecthttp "go_wp/internal/module/project/http"
	"go_wp/internal/templates"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/publish"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

type headingLinkContent struct{}

func (headingLinkContent) ResolveString(key string) (string, error) {
	if key == "article.title" {
		return "画布绑定课程说明", nil
	}
	return "", nil
}

// TestEditorHeadingLinkBrowser 使用真实编辑器、检查器、编译器及本地发布存储；草稿只存在这次测试的临时目录。
func TestEditorHeadingLinkBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("设置 GOWP_EDITOR_BROWSER=1 使用本机 Chromium")
	}
	const original = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"intro","type":"core.heading","props":{"text":"春日手作课堂"}},{"id":"jump","type":"core.button","props":{"text":"查看详情","action":"internal","value":"/"}},{"id":"content","type":"core.container","props":{"tag":"section"},"children":[{"id":"first","type":"core.heading","props":{"text":"报名说明","anchorId":"author-first"}},{"id":"second","type":"core.heading","props":{"text":"报名说明"}},{"id":"heading-second","type":"core.heading","props":{"text":"较早的作者节点","anchorId":"heading-second-2"}},{"id":"bound","type":"core.heading","props":{"text":"不该显示的默认文案","binding":{"field":"article.title"}}},{"id":"private","type":"core.heading","hidden":true,"props":{"text":"隐藏标题"}},{"id":"locked","type":"core.heading","locked":true,"props":{"text":"不可写锚点"}}]}]}`
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{360, 412, 1366} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			dir := t.TempDir()
			draft := filepath.Join(dir, "draft.json")
			if err := os.WriteFile(draft, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			version := 1
			var built publish.Locator
			store := &publish.LocalStore{Root: dir}
			active := &publish.LocalPublicationStore{ActiveRoot: filepath.Join(dir, "public", "active")}
			router := newInspectorRouter(t)
			view.SetAdminPort(view.AdminPort{CSRFToken: func(*web.Ctx) string { return "test" }})
			t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
			router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
			router.Group("").Fragment().POST("/workbench/outline", (&Handle{}).OutlineTree)
			view.InstallOnRouter(router)
			router.Group("").Fragment().POST("/workbench/settings", projecthttp.WorkbenchSettingsPanel)
			router.Group("").Fragment().POST("/workbench/seo-score-panel", projecthttp.WorkbenchSeoScorePanel)
			if err := router.Group("/workbench").BindViews(); err != nil {
				t.Fatal(err)
			}
			assets, err := templates.EmbeddedStaticFS()
			if err != nil {
				t.Fatal(err)
			}
			router.StaticFS("/static", assets)
			ok := func(c *web.Ctx, data any) {
				c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "", "data": data})
			}
			compile := func(raw []byte, mode builder.CompileMode) (string, error) {
				p, err := builder.ParsePage(raw)
				if err != nil {
					return "", err
				}
				cp, err := builder.Compile(p, builder.WithComponentSet(set), builder.WithCompileMode(mode), builder.WithContentResolver(headingLinkContent{}))
				if err != nil {
					return "", err
				}
				return builder.RenderDocument(cp)
			}
			router.GET("/editor", func(c *web.Ctx) {
				mu.Lock()
				defer mu.Unlock()
				raw, err := os.ReadFile(draft)
				if err != nil {
					c.WriteHeader(500)
					return
				}
				meta, _ := json.Marshal(map[string]any{"pageId": "demopage", "version": version, "draftPath": "/course", "target": map[string]any{"type": "page", "save": map[string]any{"path": "/api/page/draft/save"}, "saveBody": map[string]any{"versionKey": "expectedVersion"}}})
				data := map[string]any{"title": "手作课", "pageId": "demopage", "csrf_token": "test", "lang": "zh-CN", "jsVer": "test", "previewURL": "/workbench/preview?editor=1", "document": string(raw), "meta": string(meta), "schemas": "{}", "isBlock": false, "isTemplate": false, "t": func(_, f string) string { return f }}
				c.HTML(200, "workbench/layout.html", data)
			})
			preview := func(c *web.Ctx) {
				var raw []byte
				var err error
				if d := c.PostFormValue("draftDocument"); d != "" {
					raw = []byte(d)
				} else {
					mu.Lock()
					raw, err = os.ReadFile(draft)
					mu.Unlock()
				}
				markup, err := compile(raw, builder.CompileModePreview)
				if err != nil {
					c.String(422, "%s", err)
					return
				}
				if c.Request().Method == http.MethodPost || c.QueryValue("editor") == "1" {
					markup = injectEditorBridge(markup, func(_, f string) string { return f })
				}
				c.Bytes(200, "text/html; charset=utf-8", []byte(markup))
			}
			router.GET("/workbench/preview", preview)
			router.POST("/workbench/preview", preview)
			router.POST("/workbench/preview/node", (&Handle{}).NodePreview).JSON()
			router.POST("/api/page/draft/save", func(c *web.Ctx) {
				type saveInput struct {
					DraftDocument   json.RawMessage `json:"draftDocument"`
					ExpectedVersion int             `json:"expectedVersion"`
				}
				mu.Lock()
				defer mu.Unlock()
				req, e := binding.JSON[saveInput](c)
				if e != nil {
					c.WriteHeader(400)
					return
				}
				if req.ExpectedVersion != version {
					c.WriteHeader(409)
					return
				}
				if e := os.WriteFile(draft, req.DraftDocument, 0600); e != nil {
					c.WriteHeader(500)
					return
				}
				version++
				ok(c, map[string]any{"draftVersion": version})
			})
			router.POST("/api/page/build", func(c *web.Ctx) {
				mu.Lock()
				defer mu.Unlock()
				raw, e := os.ReadFile(draft)
				if e == nil {
					var h string
					h, e = compile(raw, builder.CompileModePublish)
					if e == nil {
						var a *publish.Artifact
						a, e = publish.NewArtifact([]byte(h), &publish.Manifest{SourceID: "demopage", SourceType: "page", Lang: "zh-CN", CanonicalPath: "/course"})
						if e == nil {
							built, e = store.PutArtifact(a)
						}
					}
				}
				if e != nil {
					c.String(500, "%s", e)
					return
				}
				ok(c, map[string]any{"performance": map[string]any{
					"passed": true, "incomplete": false, "issues": []any{},
					"scores":     map[string]int{"performance": 85, "accessibility": 90, "best-practices": 90, "seo": 95, "geo": 100},
					"thresholds": map[string]int{"performance": 85, "accessibility": 90, "best-practices": 90, "seo": 95},
					"metrics":    map[string]any{"fcp": 1000, "lcp": 1800, "tbt": 100, "cls": 0, "si": 2000},
				}})
			})
			router.POST("/api/page/publish", func(c *web.Ctx) {
				mu.Lock()
				defer mu.Unlock()
				if e := active.Activate("/course", built); e != nil {
					c.String(500, "%s", e)
					return
				}
				ok(c, nil)
			})
			router.GET("/course", func(c *web.Ctx) {
				a, _, e := active.ActiveArtifact(store, "/course")
				if e != nil || a == nil {
					c.WriteHeader(404)
					return
				}
				c.Bytes(200, "text/html; charset=utf-8", a.Entries["index.html"])
			})
			server := httptest.NewServer(router)
			defer server.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "python3", "../fixtures/heading_link_browser.py", server.URL, strconv.Itoa(width))
			out, e := cmd.CombinedOutput()
			if e != nil {
				t.Fatalf("浏览器实操失败：%v\n%s", e, out)
			}
			t.Log(string(out))
		})
	}
}
