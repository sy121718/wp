package pagehttp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectcontract "go_wp/internal/module/project/contract"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func staleOverviewHandle(t *testing.T, projects []projectcontract.ProjectResp,
	res *pagedto.StalePageListResp, err error) (*pagesAdminHandle, *filterPageList) {
	t.Helper()
	h, pages, _ := newFilterPagesHandle(t, projects)
	pages.staleRes = res
	pages.staleErr = err
	return h, pages
}

func renderStalePage(t *testing.T, h *pagesAdminHandle) *httptest.ResponseRecorder {
	t.Helper()
	return stalePageResponse(t, h, http.StatusOK)
}
func stalePageResponse(t *testing.T, h *pagesAdminHandle, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(newPageErrTestRender(t))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	router.GET("/admin/pages/stale", h.PagesStalePage)
	if err := router.Group("/admin/pages/stale").BindViews(); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/pages/stale", nil))
	if rec.Code != wantStatus {
		t.Fatalf("渲染 /admin/pages/stale 失败：%d，body=%s", rec.Code, rec.Body.String())
	}
	return rec
}

func TestPagesStaleOverviewRendersWholeSiteList(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(*web.Ctx, string, string) bool { return true },
		Resource: func(_ *web.Ctx, path, _ string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })

	res := &pagedto.StalePageListResp{
		Total: 12, Limit: 8, Truncated: true,
		Pages: []pagedto.StalePageResp{
			{ID: "pg1", ProjectID: "p1", ProjectName: "官网", Title: "首页", Path: "/about", Published: true, Stale: true},
			{ID: "pg2", ProjectID: "p2", ProjectName: "活动站", Path: "/draft-only", Published: false, Stale: true},
		},
	}
	h, pages := staleOverviewHandle(t, twoProjects(), res, nil)

	body := renderStalePage(t, h).Body.String()

	if pages.staleGot == nil {
		t.Fatal("待重建页没有调用 ListStalePages：清单没接线")
	}
	if pages.staleGot.ProjectID != "" {
		t.Fatalf("取数的 ProjectID = %q，期望空串：传了工程 id 就变成「本工程待重建」", pages.staleGot.ProjectID)
	}
	if !pages.staleGot.Paged || pages.staleGot.Page != 0 || pages.staleGot.Limit != 0 {
		t.Fatalf("控制器应原样传入缺省页参数，由业务层决定窗口，实际 page=%d limit=%d", pages.staleGot.Page, pages.staleGot.Limit)
	}
	if !pages.staleGot.Descending {
		t.Error("取数应按标记时间倒序")
	}
	for _, want := range []string{
		"全站待重建",
		"（12）",
		"/about", "官网",
		"/draft-only", "活动站",
		"未上线",
		"/workbench?id=pg1",
		"清单只列了前 8 条",
		"/admin/pages/stale/rebuild",
		`name="all" value="1"`, `name="keyword"`,
		"</html>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("待重建页缺少 %q", want)
		}
	}
}

func TestPagesStaleOverviewEmptyState(t *testing.T) {
	h, _ := staleOverviewHandle(t, twoProjects(),
		&pagedto.StalePageListResp{Pages: []pagedto.StalePageResp{}, Limit: staleOverviewTestLimit}, nil)
	body := renderStalePage(t, h).Body.String()

	if !strings.Contains(body, "当前没有待重建的页面") {
		t.Error("空清单时应显示空态")
	}
	if strings.Contains(body, "本次读不到") {
		t.Error("空清单不是读取失败")
	}
	if !strings.Contains(body, "</html>") {
		t.Fatalf("空态下整页没有渲染完（缺 </html>）")
	}
}

func TestPagesStaleOverviewUnavailableIsNotZeroConclusion(t *testing.T) {
	raw := `pq: relation "pages" does not exist (SQLSTATE 42P01)`
	h, _ := staleOverviewHandle(t, twoProjects(), nil, errors.New(raw))
	if overview := h.staleOverview(t.Context()); overview.Available {
		t.Error("附属概览失败时必须标明不可用")
	}
	body := stalePageResponse(t, h, http.StatusInternalServerError).Body.String()

	if !strings.Contains(body, "系统内部错误") {
		t.Error("取数失败必须显示失败态")
	}
	if strings.Contains(body, "当前没有待重建的页面") {
		t.Error("取数失败被渲染成「当前没有待重建的页面」")
	}
	for _, tok := range []string{"SQLSTATE", `relation "`, "does not exist"} {
		if strings.Contains(body, tok) {
			t.Errorf("响应体泄漏内部细节 %q", tok)
		}
	}
	if !strings.Contains(body, "</html>") {
		t.Fatalf("失败态下整页没有渲染完（缺 </html>）")
	}
}

func TestPagesStaleOverviewWithoutProjectsIsEmptyNotFailure(t *testing.T) {
	h, _ := staleOverviewHandle(t, nil, nil, pageservice.ErrProjectRequired)
	body := renderStalePage(t, h).Body.String()

	if !strings.Contains(body, "当前没有待重建的页面") {
		t.Error("没有站点工程时全站确实没有页面：这是空态")
	}
	if strings.Contains(body, "本次读不到") {
		t.Error("「没有工程」被当成读取失败")
	}
}

func TestPagesStaleReadOnlyHidesRebuild(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, _ string, method string) bool { return method == "GET" },
		Resource: func(_ *web.Ctx, path, _ string) *pageview.Resource {
			return &pageview.Resource{URL: path, Title: "资源"}
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	h, _ := staleOverviewHandle(t, twoProjects(), &pagedto.StalePageListResp{Total: 1, Pages: []pagedto.StalePageResp{{ID: "pg1", ProjectID: "p1", Path: "/read"}}}, nil)
	body := renderStalePage(t, h).Body.String()
	if !strings.Contains(body, "/read") || strings.Contains(body, "/admin/pages/stale/rebuild") {
		t.Fatal("只读清单不可输出重建表单")
	}
}
