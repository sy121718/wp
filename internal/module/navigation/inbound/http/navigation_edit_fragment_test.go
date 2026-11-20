package navigationhttp

import (
	"context"
	"errors"
	blockcontract "go_wp/internal/module/block/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationenums "go_wp/internal/module/navigation/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/auth"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
)

type editNavigationStub struct {
	navigationcontract.NavigationService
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

func editRouter(t *testing.T, h *navigationPageHandle) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.HTMLRender = templates.NewJetHTMLRender("../../../../templates", true)
	r.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	r.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	r.Use(func(c *gin.Context) { text.AttachScope(c); c.Next() })
	conf := viper.New()
	conf.Set("log.base_dir", "/tmp/navigation-edit-fragment-test-logs")
	if err := logger.Init(conf); err != nil {
		t.Fatal(err)
	}
	if err := auth.Init(nil); err != nil {
		t.Fatal(err)
	}
	store := cookie.NewStore([]byte("navigation-edit-fragment-test-secret-32-bytes"))
	r.Use(sessions.Sessions("nav-test", store))
	r.Use(func(c *gin.Context) {
		s := sessions.Default(c)
		s.Set("csrf_token", "test-csrf-token")
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		c.Next()
	})
	r.GET("/admin/navigations/edit", pageview.HTMLFragment, h.NavigationEditFragment)
	r.POST("/admin/navigations/update", pageview.HTMLFragment, h.NavigationUpdate)
	r.POST("/admin/navigations/panel", pageview.HTMLFragment, h.PanelSet)
	r.POST("/admin/navigations/panel/create", pageview.HTMLFragment, h.PanelCreate)
	return r
}

func assertNavigationJump(t *testing.T, rec *httptest.ResponseRecorder, state string, wants ...string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("提示页应为 200（不再是 303 + ?err=），实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-jump-state="`+state+`"`) {
		t.Fatalf("提示页缺少 data-jump-state=%q：%s", state, body)
	}
	if !strings.Contains(body, "</html>") {
		t.Fatal("提示页未渲染到布局尾部（模板在某一行中断）")
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("提示页缺少 %q", want)
		}
	}
}

func TestNavigationEditFragment(t *testing.T) {
	item := &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header", Title: "旧标题", Path: "/old", Target: "self", UpdatedAt: "2026-09-01T12:00:00.123456Z"}
	svc := &editNavigationStub{item: item}
	h := NewNavigationPageHandle(svc, nil, &editBlocksStub{list: []blockcontract.BlockResp{{ID: "block-1", Name: "面板一"}}})
	r := editRouter(t, h)
	for _, tc := range []struct {
		name, query string
		status      int
		fragments   bool
	}{
		{"valid", "id=row-1&project=project-1&kind=header", 200, true},
		{"wrong project", "id=row-1&project=project-2&kind=header", 404, false},
		{"wrong kind", "id=row-1&project=project-1&kind=footer", 404, false},
		{"missing id", "project=project-1&kind=header", 400, false},
		{"invalid kind", "id=row-1&project=project-1&kind=unknown", 400, false},
		{"missing project", "id=row-1&kind=header", 400, false},
		{"not found", "id=missing&project=project-1&kind=header", 404, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/navigations/edit?"+tc.query, nil))
			if rec.Code != tc.status {
				t.Fatalf("status=%d, body=%s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if !tc.fragments {
				if strings.Contains(body, "旧标题") || strings.Contains(body, "data-drawer-fragment") {
					t.Fatalf("错误响应泄露行: %s", body)
				}
				return
			}
			if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("headers=%v", rec.Header())
			}
			for _, want := range []string{`data-drawer-fragment`, `name="csrf_token" value="`, `name="expectedUpdatedAt" value="2026-09-01T12:00:00.123456Z"`, `name="projectId" value="project-1"`, `旧标题`, `面板一`, `hx-post="/admin/navigations/update?`} {
				if !strings.Contains(body, want) {
					t.Errorf("片段缺少 %q: %s", want, body)
				}
			}
			if strings.Contains(body, `role="alert"`) || strings.Contains(body, response.InternalFallback) {
				t.Error("正常导航编辑片段不应显示错误提示")
			}
			if strings.Count(body, "data-drawer-fragment") != 1 || strings.Contains(body, "<html") {
				t.Fatalf("片段根结构异常: %s", body)
			}
		})
	}
	svc.getErr = errors.New("database private detail")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/navigations/edit?id=row-1&project=project-1&kind=header", nil))
	if rec.Code != http.StatusInternalServerError || rec.Body.String() != response.InternalFallback {
		t.Fatalf("读取失败应只显示归口文案: %d %s", rec.Code, rec.Body.String())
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
			h := NewNavigationPageHandle(svc, nil, nil)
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

func TestNavigationUpdateHTMXRetainsSubmittedValues(t *testing.T) {
	item := &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header", Title: "库中标题", Path: "/saved", Target: "self", UpdatedAt: "new-token"}
	svc := &editNavigationStub{item: item}
	h := NewNavigationPageHandle(svc, nil, nil)
	r := editRouter(t, h)
	const staleText = "该菜单项已被其他窗口修改，请刷新后重试"
	i18n.InjectForTest(map[string]map[string]string{navigationenums.ErrStaleVersion: {"zh-CN": staleText}}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	values := url.Values{"projectId": {"project-1"}, "kind": {"header"}, "title": {"我写的标题"}, "path": {"/submitted"}, "target": {"blank"}, "expectedUpdatedAt": {"old-token"}}
	request := func(hx bool) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()

		req := httptest.NewRequest(http.MethodPost, "/admin/navigations/update?project=project-1&kind=header&menu=row-1", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept-Language", "zh-CN")
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		r.ServeHTTP(rec, req)
		return rec
	}
	assertFailure := func(message string) {
		t.Helper()
		rec := request(true)
		if rec.Code != http.StatusOK {
			t.Fatalf("失败响应: %d %v", rec.Code, rec.Header())
		}
		body := rec.Body.String()
		for _, want := range []string{`data-drawer-fragment`, `name="csrf_token" value="`, `value="我写的标题"`, `value="/submitted"`, `value="old-token"`, `value="blank" selected`, `role="alert"`, message} {
			if !strings.Contains(body, want) {
				t.Errorf("失败回填缺少 %q: %s", want, body)
			}
		}
		if strings.Contains(body, "database private detail") || strings.Contains(body, "库中标题") {
			t.Fatalf("失败响应泄露内部错误或覆盖提交值: %s", body)
		}
	}
	assertFailure("参数错误")
	if svc.lastUpdate != nil {
		t.Fatal("缺少菜单项 ID 时不应调用更新服务")
	}
	values.Set("id", item.ID)
	svc.updateErr = navigationenums.ErrDetail(navigationenums.ErrStaleVersion, "首页")
	assertFailure(staleText + "：首页")
	svc.updateErr = errors.New("database private detail")
	assertFailure(navigationInternalFallback)
	if svc.lastUpdate == nil || svc.lastUpdate.ExpectedUpdatedAt == nil || *svc.lastUpdate.ExpectedUpdatedAt != "old-token" {
		t.Fatalf("乐观锁未传递: %+v", svc.lastUpdate)
	}
	// 页面写通道只有一种协议：HTMX 失败回填抽屉片段；非 HTMX 失败走共享失败出口，
	// 两者都必须带 role="alert"；非 HTMX 保留真实失败状态码（不再装作 200 成功）。
	for _, hx := range []bool{true, false} {
		failed := request(hx)
		wantStatus := http.StatusOK
		if !hx {
			wantStatus = http.StatusBadRequest
		}
		if failed.Code != wantStatus || !strings.Contains(failed.Body.String(), `role="alert"`) {
			t.Fatalf("失败应回填片段并保留真实状态（hx=%v）：%d", hx, failed.Code)
		}
	}
	svc.updateErr = nil
	success := request(true)
	if success.Code != 200 || !strings.Contains(success.Body.String(), `role="status"`) {
		t.Fatalf("成功后应回结果片段: %d %s", success.Code, success.Body.String())
	}
	if success.Header().Get("Location") != "" || success.Header().Get("HX-Redirect") != "" {
		t.Fatalf("后端不得控制导航: %v", success.Header())
	}
}

func TestNavigationEditPostRequiresVersionToken(t *testing.T) {
	for _, path := range []string{"/admin/navigations/update", "/admin/navigations/panel"} {
		t.Run(path, func(t *testing.T) {
			svc := &editNavigationStub{item: &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header"}}
			r := editRouter(t, NewNavigationPageHandle(svc, nil, nil))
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
	svc := &editNavigationStub{item: &navigationdto.NavigationResp{ID: "row-1", ProjectID: "project-1", Kind: "header"}}
	h := NewNavigationPageHandle(svc, nil, &editBlocksStub{created: &blockcontract.BlockResp{ID: "block-1"}})
	r := editRouter(t, h)
	values := url.Values{"id": {"row-1"}, "projectId": {"project-1"}, "kind": {"header"}, "title": {"我的菜单"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/navigations/panel/create?project=project-1&kind=header&menu=row-1", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("新建块成功应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `role="status"`) {
		t.Fatalf("成功提示应使用共享组件：%s", body)
	}
	if !strings.Contains(body, "/workbench?block=block-1") || !strings.Contains(body, "returnUrl=") {
		t.Fatalf("业务视图应声明下一步链接（工作台 + returnUrl）：%s", body)
	}
	if strings.Contains(body, "jump-page") || strings.Contains(body, "meta http-equiv") {
		t.Fatalf("不得再走整页跳转提示：%s", body)
	}
	if rec.Header().Get("Location") != "" || rec.Header().Get("HX-Redirect") != "" {
		t.Fatalf("新建块不应走后端导航头: %v", rec.Header())
	}
}

func TestNavigationPanelHTMXRetainsExplicitClear(t *testing.T) {
	oldPanel := "old-block"
	svc := &editNavigationStub{item: &navigationdto.NavigationResp{
		ID: "row-1", ProjectID: "project-1", Kind: "header", Title: "数据库标题", Path: "/saved",
		Target: "self", PanelBlockID: &oldPanel, PanelWidth: "full", UpdatedAt: "new-token",
	}, updateErr: errors.New("private database detail")}
	h := NewNavigationPageHandle(svc, nil, &editBlocksStub{list: []blockcontract.BlockResp{{ID: oldPanel, Name: "旧块"}}})
	r := editRouter(t, h)
	values := url.Values{"id": {"row-1"}, "projectId": {"project-1"}, "kind": {"header"},
		"menu": {"row-1"}, "title": {"用户标题"}, "path": {""}, "target": {"blank"},
		"panelBlockId": {""}, "panelWidth": {"auto"}, "expectedUpdatedAt": {"old-token"}}
	request := func(hx bool) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()

		req := httptest.NewRequest(http.MethodPost, "/admin/navigations/panel?project=project-1&kind=header&menu=row-1", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		r.ServeHTTP(rec, req)
		return rec
	}
	rec := request(true)
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") != "" {
		t.Fatalf("失败分档: %d %v", rec.Code, rec.Header())
	}
	body := rec.Body.String()
	for _, want := range []string{`data-drawer-fragment`, `value="用户标题"`, `name="path" class="form-input" value=""`, `name="expectedUpdatedAt" value="old-token"`, `value="auto" selected`, `role="alert"`} {
		if !strings.Contains(body, want) {
			t.Errorf("回填缺少 %q: %s", want, body)
		}
	}
	if strings.Contains(body, `value="old-block" selected`) || strings.Contains(body, "数据库标题") || strings.Contains(body, "private database detail") {
		t.Fatalf("清空面板或输入值被库中旧值覆盖: %s", body)
	}
	if svc.lastUpdate == nil || svc.lastUpdate.PanelBlockID == nil || *svc.lastUpdate.PanelBlockID != "" {
		t.Fatalf("面板清空未传给服务: %+v", svc.lastUpdate)
	}
	if failed := request(false); failed.Code != http.StatusBadRequest || !strings.Contains(failed.Body.String(), `role="alert"`) {
		t.Fatalf("面板非 HTMX 失败应保留真实状态并回失败片段: %d", failed.Code)
	}
	svc.updateErr = nil
	if success := request(true); success.Code != http.StatusOK || !strings.Contains(success.Body.String(), `role="status"`) {
		t.Fatalf("面板成功应回结果片段: %d %s", success.Code, success.Body.String())
	}
}
