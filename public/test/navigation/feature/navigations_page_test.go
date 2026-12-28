package feature

import (
	"context"
	"go_wp/pkg/i18n"
	"go_wp/public/lang"
	"golang.org/x/net/html"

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

func renderNavigationsPage(t *testing.T, page func(*web.Ctx) (any, error), projectID, language string, perms map[string]bool) string {
	t.Helper()
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			if method == "POST" && path == "/api/navigation/delete" {
				return &pageview.Resource{Title: "删除"}
			}
			if method == "POST" && path == "/api/navigation/move" {
				return &pageview.Resource{Title: "排序"}
			}
			return nil
		},
		CanAccess: func(_ *web.Ctx, _ string, _ string) bool { return len(perms) > 0 },
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/navigations", page)
	if err := router.Group("/admin/navigations").BindViews(); err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/navigations?project="+projectID+"&kind=header", nil)
	req.Header.Set("Accept-Language", language)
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
	router.GET("/admin/navigations/new", page)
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
	handle := navigationhttp.NewPageHandle(navSvc, projects, projectservice.NewSiteService(db, nil), nil)
	body := renderNavigationsPage(t, handle.NavigationsPage, projectID, "zh-CN", map[string]bool{"navigation:update": true})
	for _, want := range []string{"导航菜单", "首页", "新品", "/admin/navigations/new"} {
		if !strings.Contains(body, want) {
			t.Errorf("页面缺少 %q", want)
		}
	}

	for _, want := range []string{
		`method="post" action="/api/navigation/move"`,
		`name="dir" value="up"`,
		`name="dir" value="down"`,
		`form="nav-move-`,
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

	navSvc.Link(navigationservice.NavigationLinkDeps{Source: navigationservice.NewSourceResolver(pages, nil, nil, nil)})

	projects := projectservice.NewService(db)
	handle := navigationhttp.NewPageHandle(navSvc, projects, projectservice.NewSiteService(db, nil), nil)
	body := renderNavigationNewPage(t, handle.NavigationNewPage, projectID, map[string]bool{"navigation:update": true})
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

	withoutUpdate := renderNavigationsPage(t, handle.NavigationsPage, projectID, "zh-CN", map[string]bool{})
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

func TestNavigationConfirmationLanguages(t *testing.T) {
	db, _, navSvc, projectID := newNavigationEnv(t)
	title := `A "<b>&{title}`
	addNavItem(t, navSvc, projectID, title, "/sample", nil, "self")
	handle := navigationhttp.NewPageHandle(navSvc, projectservice.NewService(db), projectservice.NewSiteService(db, nil), nil)
	for language, want := range map[string]string{
		"zh-CN": "确定删除「" + title + "」？它的子菜单项会一并删除。",
		"en-US": "Delete “" + title + "”? Its child items will also be deleted.",
	} {
		t.Run(language, func(t *testing.T) {
			entry, ok := lang.MustLoad().Lookup(language, "navDeleteAsk")
			if !ok {
				t.Fatal("导航删除确认缺少默认译文")
			}
			i18n.InjectForTest(map[string]map[string]string{"navDeleteAsk": {language: entry.Value}}, nil)
			t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
			body := renderNavigationsPage(t, handle.NavigationsPage, projectID, language, map[string]bool{"navigation:delete": true})
			doc, err := html.Parse(strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			for node := range doc.Descendants() {
				for _, a := range node.Attr {
					if a.Key == "data-confirm" && a.Val == want {
						return
					}
				}
			}
			t.Fatalf("删除提示未完整保留标题或语言 %q", want)
		})
	}
}
