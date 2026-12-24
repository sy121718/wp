package feature

import (
	"context"

	navigationenums "go_wp/internal/module/navigation/enums"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	navigationservice "go_wp/internal/module/navigation/service"
	pagedto "go_wp/internal/module/page/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

func renderNavigationsPage(t *testing.T, page func(*web.Ctx) (any, error), projectID string, perms map[string]bool) string {
	t.Helper()
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, _ string, _ string) bool { return len(perms) > 0 },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/navigations", page).Page(navigationhttp.NavigationsPageTemplate)
	if err := router.Group("/admin/navigations").BindViews(); err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/navigations?project="+projectID+"&kind=header", nil)
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("页面渲染失败，状态码 %d", recorder.Code)
	}
	return recorder.Body.String()
}

func renderNavigationNewPage(t *testing.T, page func(*web.Ctx) (any, error), projectID string, perms map[string]bool) string {
	t.Helper()
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, _ string, _ string) bool { return len(perms) > 0 },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/navigations/new", page).Page(navigationhttp.NavigationsNewPageTemplate)
	if err := router.Group("/admin/navigations/new").BindViews(); err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/navigations/new?project="+projectID+"&kind=header", nil)
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("新建页渲染失败，状态码 %d", recorder.Code)
	}
	return recorder.Body.String()
}

func TestNavigationsPageRenders(t *testing.T) {
	db, _, navSvc, projectID := newNavigationEnv(t)
	parentID := addNavItem(t, navSvc, projectID, "首页", "/", nil, "self")
	addNavItem(t, navSvc, projectID, "新品", "/new", &parentID, "blank")

	projects := projectservice.NewService(db)
	handle := navigationhttp.NewHandle(navSvc, projects, nil)
	body := renderNavigationsPage(t, handle.NavigationsPage, projectID, map[string]bool{string(navigationenums.NavigationUpdate): true})
	for _, want := range []string{"导航菜单", "首页", "新品", "/admin/navigations/new"} {
		if !strings.Contains(body, want) {
			t.Errorf("页面缺少 %q", want)
		}
	}

	for _, want := range []string{
		`method="post" action="/api/navigation/move"`,
		`name="dir" value="up"`,
		`name="dir" value="up"`,
		`name="dir" value="down"`,
		// 按钮属性组合随「提交期间保持禁用」的 keep-disabled 约定演进过；
		// 这里只钉住真正要守的：独立表单关联（渲染后 ID 已展开）。
		`form="nav-up-`,
		`form="nav-down-`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("排序表单缺少 原生 POST 写声明 %q", want)
		}
	}
	if strings.Contains(body, "/admin/navigations/move") {
		t.Error("页面 POST /admin/navigations/move 应已退役")
	}

	for _, want := range []string{
		`method="post" action="/api/navigation/delete"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("页面缺少 原生 POST 写端点声明 %q", want)
		}
	}
}

func TestNavigationsPageShowsSourceCandidates(t *testing.T) {
	db, pages, navSvc, projectID := newNavigationEnv(t)
	ctx := context.Background()
	if _, err := pages.Create(ctx, &pagedto.CreateReq{
		ProjectID: projectID, SiteID: defaultNavSiteID(t, db, projectID), Kind: "home", ContentTargetType: "none",
		DraftPath: "/about", DraftDocument: json.RawMessage(aboutDocument),
	}); err != nil {
		t.Fatalf("创建页面失败: %v", err)
	}

	navSvc.Link(navigationservice.NavigationLinkDeps{Source: navigationhttp.NewSourceResolver(pages, nil, nil, nil)})

	projects := projectservice.NewService(db)
	handle := navigationhttp.NewHandle(navSvc, projects, nil)
	body := renderNavigationNewPage(t, handle.NavigationNewPage, projectID, map[string]bool{string(navigationenums.NavigationUpdate): true})
	for _, want := range []string{"从已有内容添加", "/about", "页面（1）"} {
		if !strings.Contains(body, want) {
			t.Errorf("页面缺少 %q", want)
		}
	}

	for _, want := range []string{
		`action="/api/navigation/create"`,
		`name="sourceType"`,
		`name="ids"`,
		`data-write-status`,
		`data-write-result`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("来源抽屉缺少原生写声明 %q", want)
		}
	}
	if strings.Contains(body, "/admin/navigations/add-source") {
		t.Error("页面 POST /admin/navigations/add-source 应已退役")
	}

	withoutUpdate := renderNavigationsPage(t, handle.NavigationsPage, projectID, map[string]bool{})
	if !strings.Contains(withoutUpdate, "导航菜单") {
		t.Error("无更新权限时页面主体未渲染")
	}
	for _, forbidden := range []string{
		`data-drawer-open="#tpl-nav-create"`, `id="tpl-nav-create"`, `data-write-url="/api/navigation/create"`,
		`data-drawer-open="#tpl-nav-add-source"`, `id="tpl-nav-add-source"`, `data-write-outcome="add"`,
	} {
		if strings.Contains(withoutUpdate, forbidden) {
			t.Errorf("无更新权限时页面仍出现操作 %q", forbidden)
		}
	}
}

func buttonsOf(perms map[string]bool) map[string]bool {
	out := make(map[string]bool, len(perms))
	for code := range perms {
		out[strings.ReplaceAll(code, ":", ".")] = true
	}
	return out
}
