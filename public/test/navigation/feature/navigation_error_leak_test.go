package feature

import (
	"bytes"
	"errors"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"

	navigationenums "go_wp/internal/module/navigation/enums"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	"go_wp/pkg/i18n"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const navInternalKey = "ErrNavInternal"

func injectNavErrorText(t *testing.T) {
	t.Helper()
	i18n.InjectForTest(map[string]map[string]string{
		navInternalKey:              {"zh-CN": "操作失败，请稍后重试"},
		navigationenums.ErrNotFound: {"zh-CN": "请求资源不存在"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
}

var internalLeakTokens = []string{
	"SQLSTATE", "uq_", "pg_", "navigations", "constraint", "uuid", "invalid input syntax",
}

func assertNoInternalLeak(t *testing.T, body string) {
	t.Helper()
	for _, tok := range internalLeakTokens {
		if strings.Contains(body, tok) {
			t.Errorf("响应体泄漏内部细节 %q: %s", tok, body)
		}
	}
}

func callNavErrRouter(h *navigationhttp.Handle, method, target string, body []byte) *httptest.ResponseRecorder {
	r := web.New(nil)
	pageview.InstallOnRouter(r)
	api := r.Group("/api/navigation").Scene("navigation")
	api.JSON().GET("/list", h.List).OnSuccess(navigationenums.MsgListSuccess)
	api.JSON().GET("/get", h.Get).OnSuccess(navigationenums.MsgDetailSuccess)
	api.POST("/create", h.Create)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	r.ServeHTTP(w, req)
	return w
}

func TestNavigationListHidesInternalError(t *testing.T) {
	injectNavErrorText(t)
	db, _, navSvc, _ := newNavigationEnv(t)
	h := navigationhttp.NewHandle(navSvc, nil, nil)

	// 客户端非法 UUID 现由 service 明确校验并返回 400（不让驱动 22P02 透出为 500）。
	bad := callNavErrRouter(h, http.MethodGet, "/api/navigation/list?projectId=not-a-uuid&kind=header", nil)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("非法工程 id 应在参数校验处被拒（400），实际 %d，body=%s", bad.Code, bad.Body.String())
	}
	assertNoInternalLeak(t, bad.Body.String())

	// 真实内部查询失败仍必须返回 500 + 归口译文，且不泄漏内部 SQL/表名/裸 key。
	const cbName = "test:nav_list_internal_err"
	if err := db.Callback().Query().Before("gorm:query").Register(cbName, func(tx *gorm.DB) {
		if tx.Statement.Table == "navigations" {
			_ = tx.AddError(errors.New("ERROR: relation \"navigations\" constraint uq_nav (SQLSTATE 42P01)"))
		}
	}); err != nil {
		t.Fatalf("注册查询故障注入回调失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Callback().Query().Remove(cbName) })

	w := callNavErrRouter(h, http.MethodGet, "/api/navigation/list?projectId=00000000-0000-0000-0000-000000000001&kind=header", nil)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("内部查询失败状态码应为 500，实际 %d，body=%s", w.Code, w.Body.String())
	}
	assertNoInternalLeak(t, w.Body.String())
	if !strings.Contains(w.Body.String(), "操作失败，请稍后重试") {
		t.Errorf("响应体应返回归口译文，实际 %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), navInternalKey) {
		t.Errorf("响应体不得输出裸归口 key，实际 %s", w.Body.String())
	}
}

func TestNavigationCreateHidesInternalError(t *testing.T) {
	_, _, navSvc, _ := newNavigationEnv(t)
	h := navigationhttp.NewHandle(navSvc, nil, nil)

	reqBody, err := json.Marshal(map[string]any{
		"projectId": "not-a-uuid", "title": "首页", "path": "/", "kind": "header",
	})
	if err != nil {
		t.Fatalf("构造请求体失败: %v", err)
	}
	w := callNavErrRouter(h, http.MethodPost, "/api/navigation/create", reqBody)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法工程 id 应在参数校验处被拒（400），实际 %d，body=%s", w.Code, w.Body.String())
	}
	assertNoInternalLeak(t, w.Body.String())
}

func TestNavigationBusinessErrorStillExposed(t *testing.T) {
	injectNavErrorText(t)
	_, _, navSvc, _ := newNavigationEnv(t)
	h := navigationhttp.NewHandle(navSvc, nil, nil)

	w := callNavErrRouter(h, http.MethodGet, "/api/navigation/get?id=00000000-0000-0000-0000-000000000001", nil)

	if w.Code != http.StatusNotFound {
		t.Fatalf("不存在的导航项应为 404，实际 %d，body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "请求资源不存在") {
		t.Errorf("业务错误应透出对应译文，实际 %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), navigationenums.ErrNotFound) {
		t.Errorf("业务错误不得输出裸 key，实际 %s", w.Body.String())
	}
	assertNoInternalLeak(t, w.Body.String())
}
