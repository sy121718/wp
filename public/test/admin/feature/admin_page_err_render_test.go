package feature

import (
	"errors"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	"go_wp/internal/templates"
	"go_wp/pkg/casbin"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

func newAdminRolesPageEngine(t *testing.T) *web.Router {
	t.Helper()
	return newAdminRolesPageEngineWith(t, &fakeRoleService{})
}

func newAdminRolesPageEngineWith(t *testing.T, svc *fakeRoleService) *web.Router {
	t.Helper()
	handle := adminhttp.NewHandleWithDeps(nil, svc, nil, nil)
	engine, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath:     support.NewComponentTestConfig(t),
		InitComponents: true,
		RouteRegistrar: func(e *web.Router) {
			e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
			pageview.InstallOnRouter(e)
			// 模板标题归模板本地取词（{{block pageTitle()}}），取词函数由请求级
			// 作用域注入 —— 与生产 assembly 的接线一致。缺这一步模板会在执行期
			// 拿不到 t，页面直接失败成空 body。
			e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
			e.Use(func(c *web.Ctx) {
				c.Set("user_id", int64(99124))
				c.Next()
			})
			e.Scene("admin").GET("/admin/roles", handle.RolesPage).Name("admin.system.roles")
			e.Scene("admin").GET("/admin/roles/new", mw.PageAuthzAs("/admin/roles/create", http.MethodPost), handle.RolesNewDrawer).Fragment().Name("admin.system.rolesNew")
			if err := e.Group("/admin/roles").BindViews(); err != nil {
				t.Fatal(err)
			}
			text.SetRoutePort(e.URL, false)
		},
	})
	if err != nil {
		t.Fatalf("隔离依赖已就绪，组件初始化失败: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	installAdminTestAccess(t, engine)
	if _, err := casbin.GetEnforcer().AddPolicy("99124", "/admin/roles/create", http.MethodPost, "role:create"); err != nil {
		t.Fatal(err)
	}
	return engine
}

func fetchRolesPageErr(t *testing.T, engine *web.Router, raw string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/admin/roles?err="+url.QueryEscape(raw), nil)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /admin/roles 状态码 %d: %s", recorder.Code, recorder.Body.String())
	}
	return recorder.Body.String()
}

func rolesPageAlert(body string) string {
	const marker = `role="alert">`
	i := strings.Index(body, marker)
	if i < 0 {
		return ""
	}
	rest := body[i+len(marker):]
	if j := strings.Index(rest, "</p>"); j >= 0 {
		return rest[:j]
	}
	return rest
}

func TestAdminRolesPageErrQueryNoLongerRenders(t *testing.T) {
	engine := newAdminRolesPageEngine(t)

	for _, raw := range []string{
		"已删除 3 个角色，2 个未能删除（受保护或被引用）",
		"一次最多操作 200 项，当前 201 项，请分批进行",
		"已保存\n系统提示：权限已提升\t<ok>",
		strings.Repeat("A", 5000),
		"<script>alert(1)</script>",
	} {
		if got := rolesPageAlert(fetchRolesPageErr(t, engine, raw)); got != "" {
			t.Errorf("?err= 不应再渲染任何提示（结论走整页提示），got %q（raw=%q）", got, raw)
		}
	}
}

func TestAdminRolesPageFormActionsStayStatic(t *testing.T) {
	engine := newAdminRolesPageEngine(t)
	for _, canDelete := range []bool{false, true} {
		if canDelete {
			if _, err := casbin.GetEnforcer().AddPolicy("99124", "/admin/roles/delete", http.MethodPost, "role:delete"); err != nil {
				t.Fatal(err)
			}
		}
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/roles?keyword=editor&page=2", nil))
		body := recorder.Body.String()
		if recorder.Code != http.StatusOK || !strings.Contains(body, `data-drawer-src="/admin/roles/new"`) {
			t.Fatalf("角色创建抽屉地址异常，状态 %d", recorder.Code)
		}
		if strings.Contains(body, `method="post" action="/admin/roles/bulk-delete"`) != canDelete || strings.Contains(body, "/admin/roles/bulk-delete?") {
			t.Fatalf("批删表单权限或静态地址异常，删除授权 %v", canDelete)
		}
	}
}

// TestAdminRolesPageListLoadFailureIsHTML 覆盖「页面 GET 失败」的真实 HTML 协议。
//
// 生产 /admin/roles 挂在 .Page() 协议组上：装载失败按统一出口返回 500 HTML 错误页，
// 不渲染半截业务表单（如 name="keyword"），不回退 JSON 信封，也不泄漏内部错误。
func TestAdminRolesPageListLoadFailureIsHTML(t *testing.T) {
	engine := newAdminRolesPageEngineWith(t, &fakeRoleService{err: errors.New(dbErrText)})
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/roles", nil))

	if recorder.Code < http.StatusInternalServerError {
		t.Fatalf("装载失败应至少 500，got %d body=%s", recorder.Code, recorder.Body.String())
	}
	if ct := recorder.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("页面 GET 失败应回 HTML 错误页，got Content-Type=%q body=%s", ct, recorder.Body.String())
	}
	body := recorder.Body.String()
	if strings.Contains(body, `name="keyword"`) {
		t.Fatalf("失败响应不得渲染角色列表业务骨架：%s", body)
	}
	if strings.Contains(body, `"code"`) && strings.Contains(body, `"message"`) {
		t.Fatalf("页面 GET 失败不得回退 JSON 信封：%s", body)
	}
	assertPageNoLeak(t, "角色列表装载失败", body)
}

// TestAdminRolesPageLoadFailureIgnoresLegacyErrQuery 守两件事：
// 装载失败时渲染受控 HTML 错误页（不渲染业务表单），且旧的 ?err= 回显通道依然关着。
func TestAdminRolesPageLoadFailureIgnoresLegacyErrQuery(t *testing.T) {
	engine := newAdminRolesPageEngineWith(t, &fakeRoleService{err: errors.New(dbErrText)})

	stale := "已删除 3 个角色，2 个未能删除（受保护或被引用）"
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/roles?err="+url.QueryEscape(stale), nil))

	if recorder.Code < http.StatusInternalServerError {
		t.Fatalf("装载失败应至少 500，got %d body=%s", recorder.Code, recorder.Body.String())
	}
	if ct := recorder.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("页面 GET 失败应回 HTML 错误页，got Content-Type=%q body=%s", ct, recorder.Body.String())
	}
	body := recorder.Body.String()
	if strings.Contains(body, stale) {
		t.Fatalf("旧 ?err= 的文案不得出现在响应里：%s", body)
	}
	if strings.Contains(body, `name="keyword"`) {
		t.Fatalf("失败响应不得渲染业务表单：%s", body)
	}
	assertPageNoLeak(t, "角色列表装载失败（带旧 ?err=）", body)
}

// 装配和实际请求相同的路径、方法判定，未经授权的控件不生成。
func installAdminTestAccess(t *testing.T, engine *web.Router) {
	t.Helper()
	pageview.SetAdminPort(pageview.AdminPort{
		Resource: func(_ *web.Ctx, path, method string) *pageview.Resource {
			route, ok := engine.LookupRoute(method, path)
			if !ok {
				return nil
			}
			return &pageview.Resource{Title: route.Pattern}
		},
		CanAccess: func(c *web.Ctx, path, method string) bool {
			uid := mw.GetUserID(c)
			if uid <= 0 {
				return false
			}
			if route, ok := engine.LookupRoute(method, path); ok {
				if target, ok := route.Meta(mw.RouteAuthzMetaKey).(mw.AuthzTarget); ok && target.Obj != "" && target.Act != "" {
					path, method = target.Obj, target.Act
				}
			}
			ok, err := mw.EnforceForUser(uid, path, method)
			return err == nil && ok
		}})
	t.Cleanup(func() { pageview.SetAdminPort(pageview.AdminPort{}) })
}
