package analyticshttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	analyticscontract "go_wp/internal/module/analytics/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type fakeSEOAnalytics struct {
	analyticscontract.AnalyticsService
	res *analyticscontract.SummaryResp
}

func (f fakeSEOAnalytics) Summary(_ context.Context, _ *analyticscontract.SummaryReq) (*analyticscontract.SummaryResp, error) {
	return f.res, nil
}

func TestSEOPageTemplateRendersAvailableAndMissingData(t *testing.T) {
	lang := "zh-CN"
	data := map[string]any{
		"menu":          "seo",
		"csrf_token":    "test-token",
		"lang":          lang,
		"t":             templates.TranslateFunc(lang),
		"langs":         templates.LanguageOptions(lang),
		"lang_redirect": "/admin/seo",

		"Projects": []projectcontract.ProjectResp{
			{ID: "p-1", Name: "演示站"}, {ID: "p-2", Name: "备用站"},
		},
		"SelectedProject": "p-1",
		"Sites":           []projectcontract.SiteResp{{ID: "s1", Name: "主站", IsDefault: true}, {ID: "s2", Name: "分站"}},
		"Paths": []analyticscontract.PathCount{
			{Path: "/guides/seo", Views: 42, Visitors: 17},
		},
		"HasPaths": true,
		"canAccess": func(path string, method ...string) bool {
			return (path == "/api/seo/audit" || path == "/api/publication/seo-audit") && len(method) == 1 && method[0] == http.MethodPost
		},
	}
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.GET("/admin/seo", func(c *web.Ctx) {
		c.HTML(http.StatusOK, "admin/analytics/seo.html", data)
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/seo", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("页面渲染失败，状态 %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"SEO 控制台", "演示站", `name="siteId"`, `value="s1" selected`, "分站", "/guides/seo", "42", "17",
		"data-seo-audit-action", "data-seo-audit-result",
		// 体检入口已改 原生 POST 写基座：旧 data-write="custom"/data-write-url 等执行器属性已退役。
		`data-write`, `method="post" action="/api/publication/seo-audit"`,
		`data-write-target="result"`, `data-write-result`, `data-seo-audit-result`, "data-seo-audit-action",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("渲染结果缺少 %q，响应：%s", want, body)
		}
	}
	for _, forbidden := range []string{"window.fetch", "escapeHTML", "issue.Message", "data-msg-clean-lead"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("SEO 页面仍含客户端拼表代码 %q", forbidden)
		}
	}
}

func TestSEOPageTemplateRequiresAuditPermissionForAction(t *testing.T) {
	lang := "zh-CN"
	base := map[string]any{
		"menu": "seo", "csrf_token": "test-token",
		"lang": lang, "t": templates.TranslateFunc(lang),
		"langs": templates.LanguageOptions(lang), "lang_redirect": "/admin/seo",
		"Projects": []projectcontract.ProjectResp{{ID: "p-1"}}, "SelectedProject": "p-1",
		"Sites": []projectcontract.SiteResp{{ID: "s1"}},
		"Paths": []analyticscontract.PathCount{}, "HasPaths": false,
	}
	for _, granted := range []string{"", "/api/seo/audit", "/api/publication/seo-audit"} {
		base["canAccess"] = func(path string, method ...string) bool {
			return path == granted && len(method) == 1 && method[0] == http.MethodPost
		}
		body := renderAdminTemplate(t, "admin/analytics/seo.html", base)
		if strings.Contains(body, `method="post" action="/api/publication/seo-audit"`) || strings.Contains(body, "data-seo-audit-action") {
			t.Fatalf("缺少任一权限时不应渲染体检动作，已授予 %q", granted)
		}
		if !strings.Contains(body, "需要 SEO 体检权限") {
			t.Fatal("权限不足时应解释动作不可用")
		}
	}
}

func readRouterSources(dir string) (string, error) {
	chunk, err := os.ReadFile(filepath.Join(dir, "analytics_router.go"))
	if err != nil {
		return "", err
	}
	return string(chunk), nil
}

func TestSEORouteIsRegisteredOnAuthenticatedAdminGroup(t *testing.T) {

	body, err := readRouterSources(".")
	if err != nil {
		t.Fatalf("读取 analytics 路由失败：%v", err)
	}
	if !strings.Contains(body, `pages.GET("/seo",`) {
		t.Fatal("SEO 页面必须注册在已认证的 admin 页面组")
	}

	if !strings.Contains(body, `mw.PageAuthzAs("/api/seo/audit", http.MethodPost)`) {
		t.Fatal("SEO 页面 GET 必须按菜单绑定的 seo:audit 鉴权")
	}
	if !strings.Contains(body, `NewHandle(analytics, projects)`) {
		t.Fatal("SEO 页面必须复用 analytics 与 project 契约")
	}
}

func TestSEOPageHandlerUsesAnalyticsContract(t *testing.T) {
	h := NewHandle(
		fakeSEOAnalytics{res: &analyticscontract.SummaryResp{
			Paths: []analyticscontract.PathCount{{Path: "/popular", Views: 9, Visitors: 4}},
		}},
		fakeProjects{items: []projectcontract.ProjectResp{{ID: "p-1", Name: "演示站"}}},
	)
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "templates"), true))
	pageview.InstallOnRouter(engine)
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene(analyticsErrScene).Page().GET("/admin/seo", h.SEOPage)
	if err := engine.Group("/admin/seo").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/seo", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("页面请求失败，状态 %d", rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "data-seo-audit") || !strings.Contains(body, `id="seo-paths-tab" aria-controls="seo-paths" aria-selected="true"`) {
		t.Fatal("没有开放的体检站点时应省略体检并展示热门路径")
	}
	if body := rec.Body.String(); !strings.Contains(body, "/popular") {
		t.Fatalf("页面未展示 analytics 契约返回的热门路径：%s", body)
	}
}
