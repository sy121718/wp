package feature

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	adminenums "go_wp/internal/module/admin/enums"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	"go_wp/public/test/support"

	"github.com/gin-gonic/gin"
)

func newAdminPageWriteEngine(t *testing.T, svcErr error) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handle := adminhttp.NewHandleWithDeps(nil, &fakeRoleService{err: svcErr}, nil, nil, nil)
	engine := gin.New()
	engine.HTMLRender = templates.NewJetHTMLRender("../../../../internal/templates", true)
	engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	engine.POST("/admin/roles/create", pageview.HTMLFragment, handle.RolesCreate)
	engine.POST("/admin/roles/delete", pageview.HTMLFragment, handle.RolesDelete)
	return engine
}

func postAdminPageWrite(t *testing.T, engine *gin.Engine, path string, form url.Values) (string, int) {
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

			// 独立表单页的写请求也是局部提交：失败给真实状态码 + HTML 错误片段。
			if code < http.StatusBadRequest {
				t.Fatalf("写失败必须给真实状态码（>=400），got %d body=%s", code, body)
			}
			if strings.Contains(body, "<html") || strings.Contains(body, "data-jump-state") {
				t.Fatalf("写失败不得渲染整页提示：%s", body)
			}
			if !strings.Contains(body, `data-ui-error`) || !strings.Contains(body, `role="alert"`) {
				t.Fatalf("写失败必须回 HTML 错误片段（保留输入并显示原因）：%s", body)
			}
			if strings.Contains(body, `"message"`) || strings.Contains(body, `"code"`) {
				t.Fatalf("写失败不得回 JSON 信封：%s", body)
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
	if !strings.Contains(body, `data-ui-error`) {
		t.Fatalf("写失败必须回 HTML 错误片段：%s", body)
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
	src, err := os.ReadFile("../../../../internal/module/admin/inbound/http/admin_router.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(src)
	paths := []string{
		"/my/profile/update",
		"/administrators/create", "/administrators/update", "/administrators/delete", "/administrators/bulk-delete",
		"/roles/create", "/roles/update", "/roles/delete", "/roles/bulk-delete",
		"/menus/create", "/menus/update", "/menus/delete", "/menus/bulk-delete",
		"/permissions/create", "/permissions/update", "/permissions/delete", "/permissions/bulk-delete",
		"/datarules/create", "/datarules/update", "/datarules/delete", "/datarules/bulk-delete",
	}
	for _, path := range paths {
		marker := `adminPages.POST("` + path + `"`
		idx := strings.Index(source, marker)
		if idx < 0 {
			t.Errorf("找不到路由 %s", path)
			continue
		}
		line := source[idx:]
		if end := strings.IndexByte(line, '\n'); end >= 0 {
			line = line[:end]
		}
		if !strings.Contains(line, "view.HTMLFragment") {
			t.Errorf("%s 未声明 view.HTMLFragment：失败会走整页协议", path)
		}
	}
}
