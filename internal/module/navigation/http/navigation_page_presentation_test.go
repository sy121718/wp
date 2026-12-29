package navigationhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gsessions "github.com/gorilla/sessions"

	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationenums "go_wp/internal/module/navigation/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type pagePresentationNavigationStub struct {
	treeSite    string
	sourceCalls int
	sourceSite  string
	tree        []*navigationdto.NavigationNode
	groups      []navigationcontract.SourceGroup
}

func (s *pagePresentationNavigationStub) TreeBySite(_ context.Context, _, siteID, _ string) ([]*navigationdto.NavigationNode, error) {
	s.treeSite = siteID
	return s.tree, nil
}

func (s *pagePresentationNavigationStub) SourceGroups(_ context.Context, _, siteID string) ([]navigationcontract.SourceGroup, error) {
	s.sourceCalls++
	s.sourceSite = siteID
	return s.groups, nil
}

type pagePresentationProjectStub struct {
	projectcontract.SiteReader
	projectcontract.ProjectReader
	listErr error
	siteErr error
}

func (s *pagePresentationProjectStub) List(_ context.Context) ([]projectcontract.ProjectResp, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return []projectcontract.ProjectResp{{ID: "project-1", Name: "示例工程"}}, nil
}

func TestNavigationsPageRowPresentationComesFromTemplate(t *testing.T) {
	svc := &pagePresentationNavigationStub{

		tree: []*navigationdto.NavigationNode{
			{ID: "row-self", Title: "首页", Path: "/", Target: "self"},
			{ID: "row-blank", Title: "新品", Path: "/new", Target: "blank", Children: []*navigationdto.NavigationNode{
				{ID: "row-child", Title: "子项", Path: "/new/a", Target: "blank"},
			}},
			{ID: "row-unknown", Title: "历史项", Path: "/legacy", Target: "_self"},
		},
		groups: []navigationcontract.SourceGroup{
			{Type: "page", Items: []navigationcontract.SourceCandidate{
				{ID: "page-1", Title: "关于我们", URL: "/about"},
			}},
			{Type: "category", Items: []navigationcontract.SourceCandidate{
				{ID: "cat-1", Title: "新闻", URL: "/news"},
			}},

			{Type: "block", Items: []navigationcontract.SourceCandidate{
				{ID: "blk-1", Title: "页脚块", URL: "/block/1"},
			}},
		},
	}
	body := renderNavigationsPageBody(t, svc)

	for _, tc := range []struct{ rowID, title, path, wantLabel string }{
		{"row-self", "首页", "/", "当前窗口"},
		{"row-blank", "新品", "/new", "新标签页"},
		{"row-unknown", "历史项", "/legacy", "当前窗口"},
	} {
		row := rowHTML(t, body, tc.rowID)
		if !strings.Contains(row, `data-label="打开方式">`+tc.wantLabel+"</td>") {
			t.Errorf("行 %s 的打开方式列不是「%s」：%s", tc.rowID, tc.wantLabel, row)
		}

		want := `data-filter-text="` + tc.title + " " + tc.path + " " + tc.wantLabel + `"`
		if !strings.Contains(row, want) {
			t.Errorf("行 %s 的可筛文本未用列内同一份文案，期望含 %s：%s", tc.rowID, want, row)
		}
	}

	child := rowHTML(t, body, "row-child")
	if !strings.Contains(child, `class="tree-cell" data-tree-depth="1"`) {
		t.Errorf("子行未把层级放进 CSS 变量：%s", child)
	}
	if !strings.Contains(child, "↳ 子项") {
		t.Errorf("缩进之外仍需保留层级线索（↳ 前缀）：%s", child)
	}
	if strings.Contains(child, "padding-left") {
		t.Errorf("行内不再产出缩进像素（间距归 theme.css 的 .tree-cell）：%s", child)
	}
	if !strings.Contains(rowHTML(t, body, "row-self"), `class="tree-cell" data-tree-depth="0"`) {
		t.Errorf("顶级行层级应为 0：%s", rowHTML(t, body, "row-self"))
	}

}

func newNavigationsPageTestRouter(t *testing.T,
	nav *pagePresentationNavigationStub, projects projectcontract.ProjectReader) *web.Router {
	t.Helper()
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	if err := logger.Init(logger.Config{BaseDir: "/tmp/navigation-page-presentation-test-logs"}); err != nil {
		t.Fatal(err)
	}
	if err := auth.Init(auth.Config{}); err != nil {
		t.Fatal(err)
	}
	store := gsessions.NewCookieStore([]byte("navigation-page-presentation-test-secret-32b"))
	router.Use(func(c *web.Ctx) {
		sess, err := store.Get(c.Request(), "nav-test")
		if err != nil {
			c.Next()
			return
		}
		c.Set("session", sess)
		c.Next()
	})
	router.Use(func(c *web.Ctx) {
		raw, ok := c.Get("session")
		if !ok {
			return
		}
		s := raw.(*gsessions.Session)
		s.Values["csrf_token"] = "test-csrf-token"
		if err := s.Save(c.Request(), c.Writer()); err != nil {
			t.Fatal(err)
		}

		c.Next()
	})
	pageview.SetAdminPort(pageview.AdminPort{
		CanAccess: func(_ *web.Ctx, path, method string) bool {
			return method == http.MethodPost && (path == "/api/navigation/update" || path == "/api/navigation/delete" || path == "/api/navigation/delete-bulk")
		},
	})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	h := &Handle{treeBySite: nav.TreeBySite, sourceGroups: nav.SourceGroups, projects: projects, sites: projects.(projectcontract.SiteReader)}
	router.Group("").GET("/admin/navigations", h.NavigationsPage)
	router.Group("").GET("/admin/navigations/new", h.NavigationNewPage)
	if err := router.Group("/admin/navigations").BindViews(); err != nil {
		t.Fatal(err)
	}
	return router
}

func renderNavigationsPageBody(t *testing.T, nav *pagePresentationNavigationStub) string {
	t.Helper()
	router := newNavigationsPageTestRouter(t, nav, &pagePresentationProjectStub{})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/navigations?project=project-1&kind=header", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("页面渲染失败：%d %s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestNavigationsPageLoadFailureRendersErrorPage(t *testing.T) {

	rawErr := errors.New(`pq: relation "navigations" does not exist`)

	for _, tc := range []struct {
		name       string
		acceptLang string
		entries    map[string]map[string]string
		wantMsg    string
	}{
		{
			name:       "zh-CN",
			acceptLang: "zh-CN",
			entries: map[string]map[string]string{
				"uiInternalErr": {"zh-CN": "操作失败，请稍后重试"},
			},
			wantMsg: "操作失败，请稍后重试",
		},
		{
			name:       "en-US",
			acceptLang: "en-US",
			entries: map[string]map[string]string{
				"uiInternalErr": {"en-US": "Operation failed, please try again later"},
			},
			wantMsg: "Operation failed, please try again later",
		},
		{

			name:       "词条缺席回落兜底",
			acceptLang: "en-US",
			entries:    nil,
			wantMsg:    response.InternalFallback,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i18n.InjectForTest(tc.entries, nil)
			t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

			router := newNavigationsPageTestRouter(t, &pagePresentationNavigationStub{},
				&pagePresentationProjectStub{listErr: rawErr})
			req := httptest.NewRequest(http.MethodGet, "/admin/navigations?project=project-1&kind=header", nil)
			req.Header.Set("Accept-Language", tc.acceptLang)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			body := rec.Body.String()
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("取数失败的状态码应为 500，得到 %d：%s", rec.Code, body)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
				t.Errorf("页面失败应走 Jet 错误页，得到 %q", ct)
			}
			if !strings.Contains(body, "data-ui-error") {
				t.Errorf("页面失败应渲染 Jet 错误模板：%s", body)
			}

			for _, banned := range []string{`id="adminRail"`, `id="adminMenu"`} {
				if strings.Contains(body, banned) {
					t.Errorf("失败出口不该带后台导航壳（出现 %q）：%s", banned, body)
				}
			}
			if !strings.Contains(body, tc.wantMsg) {
				t.Errorf("失败响应应含归口文案 %q，实际：%s", tc.wantMsg, body)
			}

			if strings.Contains(body, rawErr.Error()) {
				t.Errorf("内部错误原文漏进了响应：%s", body)
			}
		})
	}
}

func TestNavigationsPageFacingErrorTextResolvesPerRequestLanguage(t *testing.T) {

	for _, tc := range []struct {
		name       string
		acceptLang string
		entries    map[string]map[string]string
		err        error
		want       string
		absent     []string
	}{
		{
			name:       "纯 key / 词条在场 zh-CN",
			acceptLang: "zh-CN",
			entries: map[string]map[string]string{
				navigationenums.ErrPathTaken: {"zh-CN": "同工程同类型下已存在相同路径的导航项", "en-US": "A navigation item with the same path already exists in this project and type."},
			},
			err:    navigationenums.Err(navigationenums.ErrPathTaken),
			want:   "同工程同类型下已存在相同路径的导航项",
			absent: []string{"MsgInternalError"},
		},
		{
			name:       "纯 key / 词条在场 en-US",
			acceptLang: "en-US",
			entries: map[string]map[string]string{
				navigationenums.ErrPathTaken: {"zh-CN": "同工程同类型下已存在相同路径的导航项", "en-US": "A navigation item with the same path already exists in this project and type."},
			},
			err:    navigationenums.Err(navigationenums.ErrPathTaken),
			want:   "A navigation item with the same path already exists in this project and type.",
			absent: []string{"MsgInternalError"},
		},
		{
			// 词条缺席时不能把裸 key 交给前端（AGENTS.md 取词规则），给归口文案。
			name:       "纯 key / 词条缺席 → 归口文案",
			acceptLang: "en-US",
			entries:    nil,
			err:        navigationenums.Err(navigationenums.ErrPathTaken),
			want:       response.InternalFallback,
			absent:     []string{navigationenums.ErrPathTaken, "uiInternalErr"},
		},
		{
			// 词条缺席时同样给归口文案；定位细节不上屏。
			name:       "key+定位 / 词条缺席 → 归口文案",
			acceptLang: "zh-CN",
			entries:    nil,
			err:        navigationenums.ErrDetail(navigationenums.ErrStaleVersion, "首页"),

			want:   response.InternalFallback,
			absent: []string{navigationenums.ErrStaleVersion, "uiInternalErr"},
		},
		{
			name:       "key+定位 / 词条在场 en-US → 英文 + 受控定位",
			acceptLang: "en-US",
			entries: map[string]map[string]string{
				navigationenums.ErrStaleVersion: {"zh-CN": "该菜单项已被其他窗口修改，请刷新后重试", "en-US": "This menu item was changed in another window; refresh and try again"},
			},
			err: navigationenums.ErrDetail(navigationenums.ErrStaleVersion, "首页"),

			want:   "This menu item was changed in another window; refresh and try again",
			absent: []string{"ErrStaleVersion"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i18n.InjectForTest(tc.entries, nil)
			t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

			router := newNavigationsPageTestRouter(t, &pagePresentationNavigationStub{},
				&pagePresentationProjectStub{listErr: tc.err})
			req := httptest.NewRequest(http.MethodGet, "/admin/navigations", nil)
			req.Header.Set("Accept-Language", tc.acceptLang)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			body := rec.Body.String()

			if rec.Code != http.StatusBadRequest && rec.Code != http.StatusConflict {
				t.Fatalf("业务错误应给 400/409，得到 %d：%s", rec.Code, body)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
				t.Errorf("业务错误也应走 Jet 错误页，得到 %q", ct)
			}
			if !strings.Contains(body, "data-ui-error") {
				t.Errorf("业务错误应渲染 Jet 错误模板：%s", body)
			}
			// 未装配 admin port 时业务 key 走归口文案，具体译文由词库用例覆盖；
			// 这里锁住"按请求语言渲染"这个可验证事实。
			if !strings.Contains(body, `lang="`+tc.acceptLang+`"`) {
				t.Errorf("错误页语言应跟随请求语言 %q，实际：%s", tc.acceptLang, body)
			}
			for _, a := range tc.absent {
				if strings.Contains(body, a) {
					t.Errorf("页面上漏出了裸 key %q：%s", a, body)
				}
			}
		})
	}
}

func rowHTML(t *testing.T, body, rowID string) string {
	t.Helper()

	idx := strings.Index(body, `name="ids" value="`+rowID+`"`)
	if idx < 0 {
		t.Fatalf("页面里找不到行 %q：%s", rowID, body)
	}
	start := strings.LastIndex(body[:idx], "<tr data-filter-text=")
	if start < 0 {
		t.Fatalf("行 %q 之前没有行起点", rowID)
	}
	rel := strings.Index(body[idx:], "</tr>")
	if rel < 0 {
		t.Fatalf("行 %q 没有闭合", rowID)
	}
	end := idx + rel + len("</tr>")
	return body[start:end]
}

func optionLabel(t *testing.T, body, value string) string {
	t.Helper()
	open := `<option value="` + value + `">`
	i := strings.Index(body, open)
	if i < 0 {
		t.Fatalf("页面里找不到 value=%q 的下拉项，body=%s", value, body)
	}
	rest := body[i+len(open):]
	j := strings.Index(rest, "</option>")
	if j < 0 {
		t.Fatalf("value=%q 的下拉项没有闭合", value)
	}
	return rest[:j]
}

func (s *pagePresentationProjectStub) ListSites(context.Context, string) ([]projectcontract.SiteResp, error) {
	return []projectcontract.SiteResp{{ID: "site-1", Name: "首页", Code: "a", ProjectID: "project-1", IsDefault: true}, {ID: "site-2", Name: "商城", Code: "b", ProjectID: "project-1"}}, s.siteErr
}

func TestNavigationSiteFailureDoesNotExpandScope(t *testing.T) {
	svc := &pagePresentationNavigationStub{tree: []*navigationdto.NavigationNode{{Title: "工程下其他站点的菜单"}}}
	router := newNavigationsPageTestRouter(t, svc, &pagePresentationProjectStub{siteErr: errors.New("SQLSTATE 42P01")})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/navigations?project=project-1&siteId=site-1", nil))
	body := rec.Body.String()
	if rec.Code != 500 || !strings.Contains(body, "data-ui-error") || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "工程下其他站点的菜单") {
		t.Fatalf("读取站点失败必须终止列表查询: %d %s", rec.Code, body)
	}
}

func TestNavigationSiteAndSourceScope(t *testing.T) {
	svc := &pagePresentationNavigationStub{}
	router := newNavigationsPageTestRouter(t, svc, &pagePresentationProjectStub{})
	for _, tc := range []struct {
		path  string
		grant bool
		want  int
	}{
		{"/admin/navigations", true, 0}, {"/admin/navigations/new", false, 0}, {"/admin/navigations/new", true, 1},
	} {
		pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, _ string) bool { return tc.grant || path != "/api/navigation/sources" }})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", tc.path+"?project=project-1&siteId=site-2", nil))
		body := rec.Body.String()
		if rec.Code != 200 || svc.treeSite != "site-2" || svc.sourceCalls != tc.want || tc.want > 0 && svc.sourceSite != "site-2" || !strings.Contains(body, `value="site-2" selected`) {
			t.Fatalf("站点或候选范围错误：%+v %+v %s", tc, svc, body)
		}
	}
	svc.treeSite = ""
	for _, q := range []string{"project=project-1&siteId=bad", "project=bad&siteId=site-1"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/navigations?"+q, nil))
		if rec.Code != 400 || svc.treeSite != "" {
			t.Fatalf("越界参数 %s 不得读取默认站点 %d %q", q, rec.Code, svc.treeSite)
		}
	}
}
