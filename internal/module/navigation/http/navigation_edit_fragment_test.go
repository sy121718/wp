package navigationhttp

import (
	"context"
	"errors"
	blockcontract "go_wp/internal/module/block/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationenums "go_wp/internal/module/navigation/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	gsessions "github.com/gorilla/sessions"

	"go_wp/pkg/web"
)

type editNavigationStub struct {
	item       *navigationdto.NavigationResp
	getErr     error
	updateErr  error
	lastUpdate *navigationdto.UpdateReq
	getCalls   int
}

func (s *editNavigationStub) Get(_ context.Context, req *navigationdto.GetReq) (*navigationdto.NavigationResp, error) {
	s.getCalls++
	if s.item != nil && req.ID != s.item.ID {
		return nil, nil
	}
	return s.item, s.getErr
}

func (s *editNavigationStub) Update(_ context.Context, req *navigationdto.UpdateReq) (*navigationdto.NavigationResp, error) {
	s.lastUpdate = req
	return s.item, s.updateErr
}

type editBlocksStub struct {
	BlockPanelPort
	list    []blockcontract.BlockResp
	created *blockcontract.BlockResp
}

func (s *editBlocksStub) List(_ context.Context, _ *blockcontract.ListReq) ([]blockcontract.BlockResp, error) {
	return s.list, nil
}

func (s *editBlocksStub) Create(_ context.Context, _ *blockcontract.CreateReq) (*blockcontract.BlockResp, error) {
	return s.created, nil
}

func editRouter(t *testing.T, h *Handle) *web.Router {
	t.Helper()
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	r.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	if err := logger.Init(logger.Config{BaseDir: "/tmp/navigation-edit-page-test-logs"}); err != nil {
		t.Fatal(err)
	}
	if err := auth.Init(auth.Config{}); err != nil {
		t.Fatal(err)
	}
	store := gsessions.NewCookieStore([]byte("navigation-edit-page-test-secret-32-bytes"))
	r.Use(func(c *web.Ctx) {
		sess, err := store.Get(c.Request(), "nav-test")
		if err != nil {
			c.Next()
			return
		}
		c.Set("session", sess)
		c.Next()
	})
	r.Use(func(c *web.Ctx) {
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
	r.GET("/admin/navigations/edit", h.NavigationEditPage)
	r.Group("").SuccessFragment().POST("/admin/navigations/update", h.NavigationUpdate).OnSuccess(navigationenums.ActionDone, "操作已完成")
	r.Group("").SuccessFragment().POST("/admin/navigations/panel", h.PanelSet).OnSuccess(navigationenums.ActionDone, "操作已完成")
	r.Group("").Fragment().POST("/admin/navigations/panel/create", h.PanelCreate)
	if err := r.Group("/admin/navigations").BindViews(); err != nil {
		t.Fatal(err)
	}
	return r
}

func editPageHandle(svc *editNavigationStub, blocks *editBlocksStub) *Handle {
	if blocks == nil {
		blocks = &editBlocksStub{list: []blockcontract.BlockResp{{ID: "block-1", Name: "面板一"}}}
	}
	return &Handle{get: svc.Get, update: svc.Update, projects: &pagePresentationProjectStub{}, blocks: blocks}
}

func TestNavigationEditPageRendersWholePage(t *testing.T) {
	item := &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header", Title: "旧标题", Path: "/old", Target: "self", UpdatedAt: "2026-09-01T12:00:00.123456Z"}
	svc := &editNavigationStub{item: item}
	r := editRouter(t, editPageHandle(svc, nil))

	for _, tc := range []struct {
		name, query string
		status      int
	}{
		{"valid", "id=row-1&project=project-1&kind=header", 200},
		{"wrong project", "id=row-1&project=project-2&kind=header", 404},
		{"wrong kind", "id=row-1&project=project-1&kind=footer", 404},
		{"missing id", "project=project-1&kind=header", 400},
		{"invalid kind", "id=row-1&project=project-1&kind=unknown", 400},
		{"missing project", "id=row-1&kind=header", 400},
		{"not found", "id=missing&project=project-1&kind=header", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/navigations/edit?"+tc.query, nil))
			if rec.Code != tc.status {
				t.Fatalf("status=%d, body=%s", rec.Code, rec.Body.String())
			}
			if tc.status != http.StatusOK {
				return
			}
			body := rec.Body.String()
			for _, want := range []string{
				"<!DOCTYPE html>",
				`action="/admin/navigations/update?`,
				`name="expectedUpdatedAt" value="2026-09-01T12:00:00.123456Z"`,
				`name="projectId" value="project-1"`,
				"旧标题",
				"面板一",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("整页缺少 %q", want)
				}
			}
			if strings.Contains(body, "data-drawer-fragment") {
				t.Error("独立编辑页不应再渲染抽屉片段根")
			}
		})
	}

	svc.getErr = errors.New("database private detail")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/navigations/edit?id=row-1&project=project-1&kind=header", nil))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "database private detail") {
		t.Fatalf("读取失败不应泄露内部错误: %d %s", rec.Code, rec.Body.String())
	}
}

func TestNavigationEditPostRejectsOtherContext(t *testing.T) {
	for _, tc := range []struct{ name, path, project, kind string }{
		{"update project", "/admin/navigations/update", "project-2", "header"},
		{"update kind", "/admin/navigations/update", "project-1", "footer"},
		{"panel project", "/admin/navigations/panel", "project-2", "header"},
		{"panel kind", "/admin/navigations/panel", "project-1", "footer"},
		{"panel create project", "/admin/navigations/panel/create", "project-2", "header"},
		{"panel create kind", "/admin/navigations/panel/create", "project-1", "footer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &editNavigationStub{item: &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header"}}
			h := &Handle{get: svc.Get, update: svc.Update}
			r := editRouter(t, h)
			values := url.Values{"id": {"row-1"}, "projectId": {tc.project}, "kind": {tc.kind}, "title": {"意外写入"}, "expectedUpdatedAt": {"old-token"}}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(values.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound || svc.lastUpdate != nil || strings.Contains(rec.Body.String(), "意外写入") {
				t.Fatalf("跨上下文请求应在写入前拒绝: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestNavigationUpdateFailureKeepsPageContract(t *testing.T) {
	item := &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header", Title: "库中标题", Path: "/saved", Target: "self", UpdatedAt: "new-token"}
	svc := &editNavigationStub{item: item}
	h := editPageHandle(svc, nil)
	r := editRouter(t, h)
	const staleText = "该菜单项已被其他窗口修改，请刷新后重试"
	i18n.InjectForTest(map[string]map[string]string{navigationenums.ErrStaleVersion: {"zh-CN": staleText}}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	post := func(values url.Values) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/admin/navigations/update?project=project-1&kind=header&menu=row-1", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept-Language", "zh-CN")
		r.ServeHTTP(rec, req)
		return rec
	}

	base := url.Values{"projectId": {"project-1"}, "kind": {"header"}, "title": {"我写的标题"}, "path": {"/submitted"}, "target": {"blank"}}
	if rec := post(base); rec.Code != http.StatusBadRequest || svc.lastUpdate != nil {
		t.Fatalf("缺少菜单项 ID 时应在写入前拒绝: %d", rec.Code)
	}
	base.Set("id", item.ID)
	if rec := post(base); rec.Code != http.StatusBadRequest || svc.lastUpdate != nil {
		t.Fatalf("缺少版本令牌时应拒绝更新: %d", rec.Code)
	}
	base.Set("expectedUpdatedAt", "old-token")

	svc.updateErr = navigationenums.Err(navigationenums.ErrStaleVersion)
	rec := post(base)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), staleText) {
		t.Fatalf("乐观锁失败应保留 409 并给出业务原因: %d %s", rec.Code, rec.Body.String())
	}
	svc.updateErr = errors.New("database private detail")
	rec = post(base)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "database private detail") || strings.Contains(rec.Body.String(), "库中标题") {
		t.Fatalf("内部失败应保留 500 且不泄露错误或覆盖输入: %d %s", rec.Code, rec.Body.String())
	}

	svc.updateErr = nil
	rec = post(base)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `role="status"`) {
		t.Fatalf("成功后应回结论片段: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Location") != "" || rec.Header().Get("HX-Redirect") != "" {
		t.Fatalf("后端不得控制导航: %v", rec.Header())
	}
	if svc.lastUpdate == nil || svc.lastUpdate.ExpectedUpdatedAt == nil || *svc.lastUpdate.ExpectedUpdatedAt != "old-token" {
		t.Fatalf("乐观锁未传递: %+v", svc.lastUpdate)
	}
}

func TestNavigationEditPostRequiresVersionToken(t *testing.T) {
	for _, path := range []string{"/admin/navigations/update", "/admin/navigations/panel"} {
		t.Run(path, func(t *testing.T) {
			svc := &editNavigationStub{item: &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header"}}
			r := editRouter(t, (&Handle{get: svc.Get, update: svc.Update}))
			values := url.Values{"id": {"row-1"}, "projectId": {"project-1"}, "kind": {"header"}}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || svc.lastUpdate != nil {
				t.Fatalf("缺失版本令牌应拒绝更新: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestNavigationPanelCreateJumpsToWorkbench(t *testing.T) {
	pageview.SetAdminPort(pageview.AdminPort{CanAccess: func(_ *web.Ctx, path, method string) bool {
		return method == http.MethodGet && (path == "/workbench")
	}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
	svc := &editNavigationStub{item: &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header"}}
	h := editPageHandle(svc, &editBlocksStub{created: &blockcontract.BlockResp{ID: "block-1"}})
	r := editRouter(t, h)
	values := url.Values{"id": {"row-1"}, "projectId": {"project-1"}, "kind": {"header"}, "title": {"我的菜单"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/navigations/panel/create?project=other&kind=footer&menu=other", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("新建块成功应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `role="status"`) {
		t.Fatalf("成功提示应使用共享组件：%s", body)
	}
	if !strings.Contains(body, "/workbench?block=block-1") || !strings.Contains(body, "returnUrl="+url.QueryEscape("/admin/navigations?kind=header&menu=row-1&project=project-1")) {
		t.Fatalf("业务视图应声明下一步链接（工作台 + returnUrl）：%s", body)
	}
	if strings.Contains(body, "jump-page") || strings.Contains(body, "meta http-equiv") {
		t.Fatalf("不得再走整页跳转提示：%s", body)
	}
	if rec.Header().Get("Location") != "" || rec.Header().Get("HX-Redirect") != "" {
		t.Fatalf("新建块不应走后端导航头: %v", rec.Header())
	}
}

func TestNavigationPanelSetClearsExplicitly(t *testing.T) {
	oldPanel := "old-block"
	svc := &editNavigationStub{item: &navigationdto.NavigationResp{
		ID: "row-1", ProjectID: "project-1", Kind: "header", Title: "数据库标题", Path: "/saved",
		Target: "self", PanelBlockID: &oldPanel, PanelWidth: "full", UpdatedAt: "new-token",
	}}
	h := editPageHandle(svc, &editBlocksStub{list: []blockcontract.BlockResp{{ID: oldPanel, Name: "旧块"}}})
	r := editRouter(t, h)
	values := url.Values{"id": {"row-1"}, "projectId": {"project-1"}, "kind": {"header"},
		"title": {"用户标题"}, "path": {""}, "target": {"blank"},
		"panelBlockId": {""}, "panelWidth": {"auto"}, "expectedUpdatedAt": {"old-token"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/navigations/panel?project=project-1&kind=header&menu=row-1", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != "" {
		t.Fatalf("面板保存失败分档: %d %v", rec.Code, rec.Header())
	}
	if !strings.Contains(rec.Body.String(), `role="status"`) {
		t.Fatalf("面板成功应回结论片段: %s", rec.Body.String())
	}
	if svc.lastUpdate == nil || svc.lastUpdate.PanelBlockID == nil || *svc.lastUpdate.PanelBlockID != "" {
		t.Fatalf("面板清空未传给服务: %+v", svc.lastUpdate)
	}
	if svc.lastUpdate.PanelWidth == nil || *svc.lastUpdate.PanelWidth != "auto" {
		t.Fatalf("面板宽度未传给服务: %+v", svc.lastUpdate)
	}
}

// NewEditTestHandle 供外部测试包验证权限通过前不会读取编辑行。
func NewEditTestHandle(get func(context.Context, *navigationdto.GetReq) (*navigationdto.NavigationResp, error)) *Handle {
	return &Handle{get: get}
}
