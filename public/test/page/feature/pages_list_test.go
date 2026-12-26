package feature

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go_wp/internal/templates"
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
	now := time.Now()
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/pages", func(c *web.Ctx) (web.Result, error) {
		return c.View("admin/page/pages", map[string]any{

			"title": "页面管理", "menu": "pages", "t": templates.TranslateFunc("en-US"),

			"Projects": []map[string]any{{"ID": "p1", "Name": "站点A"}, {"ID": "p2", "Name": "站点B"}},
			"Pages": []map[string]any{
				{"ID": "pg1", "ProjectID": "p1", "Kind": "home", "DraftPath": "/demo", "ActivePath": "/site/demo/", "Publications": []map[string]any{{"Lang": "zh-CN", "ActivePath": "/site/demo/"}}, "Active": true, "Staged": true, "Stale": true, "Version": int64(3), "UpdatedAt": now},
				{"ID": "pg2", "ProjectID": "p1", "Kind": "home", "DraftPath": "/draft", "Active": false, "Staged": false, "Stale": false, "Version": int64(1), "UpdatedAt": now},
			},
		}), nil
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/pages", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("列表页渲染失败: %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"/demo", "/draft", "已发布", "有更新未发布", "草稿", "/workbench?id=pg1", "/site/demo/", "新建页面", "站点A"} {
		if !strings.Contains(body, want) {
			t.Fatalf("列表页缺少 %q", want)
		}
	}
}
