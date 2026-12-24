package feature

import (
	"errors"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/platform"
	"net/http"
	"net/url"
	"strings"
	"testing"

	adminenums "go_wp/internal/module/admin/enums"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/public/test/support"

	"go_wp/pkg/web"
)

func newAdminPageWriteEngine(t *testing.T, svcErr error) *web.Router {
	t.Helper()
	handle := adminhttp.NewHandleWithDeps(nil, &fakeRoleService{err: svcErr}, nil, nil)
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(engine)
	engine.POST("/admin/roles/create", handle.RolesCreate)
	engine.POST("/admin/roles/delete", handle.RolesDelete)
	return engine
}

func postAdminPageWrite(t *testing.T, engine *web.Router, path string, form url.Values) (string, int) {
	t.Helper()
	recorder, err := support.SendRequest(engine, support.RequestOptions{
		Method:  http.MethodPost,
		Path:    path,
		RawBody: []byte(form.Encode()),
		Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
	})
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	return recorder.Body.String(), recorder.Code
}

func TestAdminPageWriteFailureIsHTMLFragmentWithDeclaredStatus(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		form   url.Values
		svcErr error
	}{
		{
			name: "页面新建角色重名", path: "/admin/roles/create",
			form:   url.Values{"role_code": {"editor"}, "role_name": {"编辑"}},
			svcErr: errors.New(adminenums.ErrRoleCodeExists),
		},
		{
			name: "页面删除系统内置角色", path: "/admin/roles/delete",
			form:   url.Values{"id": {"7"}},
			svcErr: errors.New(adminenums.ErrRoleIsSystem),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine := newAdminPageWriteEngine(t, tc.svcErr)
			body, code := postAdminPageWrite(t, engine, tc.path, tc.form)

			// 表单页写请求已迁到统一 Action 协议：失败给真实状态码 + JSON 错误响应。
			if code < http.StatusBadRequest {
				t.Fatalf("写失败必须给真实状态码（>=400），got %d body=%s", code, body)
			}
			if strings.Contains(body, "<html") || strings.Contains(body, "data-jump-state") {
				t.Fatalf("写失败不得渲染整页提示：%s", body)
			}
			if !strings.Contains(body, `"code":`) || !strings.Contains(body, `"message":`) {
				t.Fatalf("写失败必须回 Action JSON 错误响应：%s", body)
			}
			// 文案是取过词的界面句子，不能是裸 key。
			if strings.Contains(body, keyOfErr(tc.svcErr)) {
				t.Fatalf("错误文案不得是裸 key：%s", body)
			}
			assertNoLeak(t, tc.name+"（body）", body)
		})
	}
}

func TestAdminPageWriteFailureCollectsInfraError(t *testing.T) {
	readLog := withTempLogDir(t)
	engine := newAdminPageWriteEngine(t, errors.New(dbErrText))
	body, code := postAdminPageWrite(t, engine, "/admin/roles/create",
		url.Values{"role_code": {"editor"}, "role_name": {"编辑"}})

	if code != http.StatusInternalServerError {
		t.Fatalf("未声明的错误按 500 打回，got %d body=%s", code, body)
	}
	if strings.Contains(body, "<html") || strings.Contains(body, "data-jump-state") {
		t.Fatalf("写失败不得渲染整页提示：%s", body)
	}
	if !strings.Contains(body, `"code":500`) {
		t.Fatalf("写失败必须回 Action JSON 500 响应：%s", body)
	}
	assertNoLeak(t, "基础设施错误分支（body）", body)

	logText := readLog()
	if !strings.Contains(logText, "uk_sys_role_code") || !strings.Contains(logText, "SQLSTATE") {
		t.Fatalf("内部错误原文必须进日志（收口 ≠ 吞掉），日志内容=%s", logText)
	}
}

// keyOfErr 取错误声明里的 key（业务错误用 errors.New(key) 构造，没有 Facing 就直接用 Error()）。
func keyOfErr(err error) string {
	if err == nil {
		return ""
	}
	var sourced interface{ Facing() (string, string) }
	if errors.As(err, &sourced) {
		key, _ := sourced.Facing()
		return key
	}
	return err.Error()
}

// TestAdminFormPageWritesDeclareHTMLFragment 钉住系统表单页的 POST 协议：
// 页面是整页，但表单提交是 HTMX 局部写入；失败必须按片段渲染。
func TestAdminFormPageWritesDeclareHTMLFragment(t *testing.T) {
	r := web.New(nil)
	adminhttp.SetupRoutes(&platform.Platform{Router: r, BaseAPI: r.Group("/api"), AdminPages: r.Group("/admin").Page()}, &adminservice.Service{}, false)
	post := make(map[string]web.Protocol)
	for _, rt := range r.Routes() {
		if rt.Method == http.MethodPost {
			post[rt.Path] = rt.Protocol
		}
	}
	paths := []string{
		"/my/profile/update",
		"/administrators/create", "/administrators/update", "/administrators/delete", "/administrators/bulk-delete",
		"/roles/create", "/roles/update", "/roles/delete", "/roles/bulk-delete",
		"/menus/create", "/menus/update", "/menus/delete", "/menus/bulk-delete",

		"/datarules/create", "/datarules/update", "/datarules/delete", "/datarules/bulk-delete",
	}
	for _, path := range paths {
		if proto, ok := post["/admin"+path]; !ok || proto != web.ProtocolAction {
			t.Errorf("%s 未挂载为统一 Action 协议，实际 %v", path, proto)
		}
	}
	for path := range post {
		if strings.HasPrefix(path, "/admin/permissions/") || strings.HasPrefix(path, "/api/permission/") {
			t.Errorf("权限维护旧入口仍存在 %s", path)
		}
	}
}
