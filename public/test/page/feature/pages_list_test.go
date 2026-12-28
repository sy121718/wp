package feature

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	"go_wp/internal/templates"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"

	"go_wp/pkg/web"
)

func TestPagesListTemplate(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method != http.MethodGet || path != "/admin/pages/new-drawer" {
				return nil
			}
			return &pageview.Resource{URL: path}
		},
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			if method == http.MethodGet {
				return path == "/admin/pages/new-drawer"
			}
			return method == http.MethodPost && (path == "/api/page/create" || path == "/api/page/draft/save" || path == "/api/project/create")
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	now := utils.JSONTime(time.Now())
	active, staged, live := "art1", "art2", "/site/demo/"
	pages := []pagedto.PageResp{
		{ID: "pg1", ProjectID: "p1", Kind: "home", DraftPath: "/demo", ActivePath: &live, Publications: []pagedto.PagePublicationResp{{Lang: "zh-CN", ActivePath: live}}, ActiveArtifactID: &active, StagedArtifactID: &staged, Stale: true, DraftVersion: 3, UpdatedAt: now},
		{ID: "pg2", ProjectID: "p1", Kind: "home", DraftPath: "/draft", DraftVersion: 1, UpdatedAt: now},
	}
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/pages", func(c *web.Ctx) (web.Result, error) {
		langs, lang := pageservice.PageListLanguages([]string{"zh-CN", "en-US"}, c.Request().URL.Query().Get("lang"))
		return c.View("admin/page/pages", map[string]any{

			"title": "页面管理", "menu": "pages", "t": templates.TranslateFunc("en-US"),

			"Projects":    []map[string]any{{"ID": "p1", "Name": "站点A"}, {"ID": "p2", "Name": "站点B"}},
			"Pages":       pageservice.PageListRows(pages, lang),
			"LangOptions": langs, "SelectedLang": lang, "SelectedState": "",
		}), nil
	})
	for _, tc := range []struct {
		query string
		live  bool
	}{{"", true}, {"?lang=zh-CN", true}, {"?lang=en-US", false}} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/pages"+tc.query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("列表页 %q 渲染失败: %d", tc.query, rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{"/demo", "/draft", "已发布", "有更新未发布", "草稿", "/workbench?id=pg1", "新建页面", "站点A"} {
			if !strings.Contains(body, want) {
				t.Fatalf("列表页 %q 缺少 %q", tc.query, want)
			}
		}
		if got := strings.Contains(body, `href="/site/demo/"`); got != tc.live {
			t.Fatalf("列表页 %q 显示线上链接 = %t，期望 %t", tc.query, got, tc.live)
		}
	}
}
