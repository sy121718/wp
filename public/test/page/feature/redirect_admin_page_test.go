package feature

import (
	"context"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	pagehttp "go_wp/internal/module/page/inbound/http"
	"go_wp/internal/templates"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestRedirectAdminPageRenders(t *testing.T) {
	db, svc, projectID := newPageService(t)
	siteID := defaultSiteIDForProject(t, db, projectID)
	ctx := context.Background()

	page, err := svc.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: siteID, Kind: "home", ContentTargetType: "none",
		DraftPath: "/handbook", DraftDocument: json.RawMessage(docV2),
	})
	if err != nil {
		t.Fatalf("创建 Page 失败: %v", err)
	}
	if _, err = svc.Build(ctx, &pagedto.BuildReq{ID: page.ID}); err != nil {
		t.Fatalf("构建失败: %v", err)
	}
	if _, err = svc.Publish(ctx, &pagedto.PublishReq{ID: page.ID}); err != nil {
		t.Fatalf("发布失败: %v", err)
	}
	if _, err = svc.CreateRedirect(ctx, &pagedto.RedirectCreateReq{
		ProjectID: projectID, SiteID: siteID, SourcePath: "/docs", TargetPath: "/handbook",
	}); err != nil {
		t.Fatalf("新增重定向失败: %v", err)
	}

	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			if method == http.MethodGet && path == "/admin/page-redirects/form" {
				return true // GET 抽屉页的授权目标就是 create POST（与生产路由元数据一致）
			}
			return method == http.MethodPost && (path == "/api/page/redirect/create" || path == "/api/page/redirect/delete")
		},
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method != http.MethodGet && !(method == http.MethodPost && path == "/api/page/redirect/delete") {
				return nil
			}
			return &pageview.Resource{URL: path, Title: "重定向"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.SetRenderer(templates.NewJetHTMLRender(filepath.Join("..", "..", "..", "..", "internal", "templates"), true))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.GET("/admin/page-redirects", pagehttp.NewHandle(svc).RedirectPage)
	if err := engine.Group("/admin/page-redirects").BindViews(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/page-redirects?project="+projectID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("页面渲染失败，状态 %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"重定向管理", "重定向列表", "新增重定向",
		"/docs", "/handbook",
		`data-drawer-src="/admin/page-redirects/form?project=` + projectID + `"`, "api/page/redirect/delete",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("渲染结果缺少 %q", want)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(body), "</html>") {
		t.Error("页面在 </html> 之前中断（模板读到缺失键或语法错误）")
	}
}
