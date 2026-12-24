package feature

import (
	"bytes"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	api := r.Group("/api/navigation").Scene("navigation").JSON()
	api.GET("/list", h.List)
	api.GET("/get", h.Get)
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
	_, _, navSvc, _ := newNavigationEnv(t)
	h := navigationhttp.NewHandle(navSvc, nil, nil)

	w := callNavErrRouter(h, http.MethodGet, "/api/navigation/list?projectId=not-a-uuid&kind=header", nil)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("非法工程 id 属内部错误，状态码应为 500，实际 %d，body=%s", w.Code, w.Body.String())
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
