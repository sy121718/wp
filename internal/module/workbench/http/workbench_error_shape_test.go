package workbenchhttp

import (
	"context"
	"errors"
	projectcontract "go_wp/internal/module/project/contract"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web/webtest"
	"go_wp/public/lang"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	workbenchenums "go_wp/internal/module/workbench/enums"
	"go_wp/pkg/web"
)

func internalErrorZhText(t *testing.T) string {
	t.Helper()
	// 归口文案的 key 是 uiInternalErr；词条真源在 public/lang。
	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("装载词条失败: %v", err)
	}
	entry, ok := seed.Lookup(lang.LangZhCN, "uiInternalErr")
	if !ok {
		t.Fatal("系统词条里没有 uiInternalErr 的 zh-CN 词条")
	}
	return entry.Value
}

func internalErrorContext() (*web.Ctx, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c := webtest.Context(nil, rec)
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/workbench/inspector?lang=zh-CN", nil))
	return c, rec
}

func TestPageInternalTextIsControlledText(t *testing.T) {
	c, _ := internalErrorContext()
	got := response.InternalText(c)
	want := internalErrorZhText(t)
	if got != want {
		t.Fatalf("归口文案 = %q，期望 %q", got, want)
	}
	if got == workbenchenums.MsgInternalError {
		t.Fatalf("归口文案不能是裸 key：%q", got)
	}
	if strings.HasPrefix(got, "Msg") || strings.HasPrefix(got, "workbench.") {
		t.Fatalf("归口文案看起来仍是 key：%q", got)
	}
}

type inspectorProjectFailure struct{ projectcontract.ProjectReader }

func (inspectorProjectFailure) DefaultLocale(context.Context, string) (string, error) {
	return "", errors.New("private: project database failure")
}

func TestInspectorHandleInternalErrorExitsAreControlled(t *testing.T) {
	handle := &Handle{svc: workbenchservice.New(nil, inspectorProjectFailure{}, nil, nil, nil, nil)}
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	router.Use(func(c *web.Ctx) { pageview.AttachScope(c); c.Next() })
	router.Group("").Fragment().POST("/workbench/inspector", handle.InspectorPanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"projectId": {"project"}, "nodeId": {"n"}, "document": {`{"root":[{"id":"n","type":"core.heading"}]}`}}
	req := httptest.NewRequest(http.MethodPost, "/workbench/inspector", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != 500 || strings.Contains(body, "private") || strings.Contains(body, response.InternalKey) || !strings.Contains(body, internalErrorZhText(t)) {
		t.Fatalf("HTTP %d %s", rec.Code, body)
	}
}

func TestInstanceSaveNotAssembledReturnsJSON(t *testing.T) {
	handle := &Handle{}
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.Scene(workbenchErrScene).JSON().POST("/workbench/instance/save", handle.InstanceSave)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/instance/save?lang=zh-CN",
		strings.NewReader(`{"id":"i1","draftDocument":{"root":[]}}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("状态码 %d，期望 503", recorder.Code)
	}
	if ct := recorder.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q，期望 JSON（text/plain 会让前端 r.json() 抛异常）", ct)
	}
	var body struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	raw := recorder.Body.String()
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("503 响应不是合法 JSON：%v\n原始正文：%q", err, raw)
	}
	if body.Code != http.StatusServiceUnavailable {
		t.Errorf("code = %d，期望 503", body.Code)
	}
	if body.Message != internalErrorZhText(t) {
		t.Errorf("message = %q，期望归口译文 %q", body.Message, internalErrorZhText(t))
	}
}

func TestInstanceReapplyNotAssembledReturnsJSON(t *testing.T) {
	handle := &Handle{}
	router := web.New(nil)
	router.Group("").Scene("workbench").JSON().POST("/workbench/instance/reapply", handle.InstanceReapply)

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/workbench/instance/reapply?lang=zh-CN",
		strings.NewReader(`{"instanceId":"i1","projectId":"p1"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("状态码 %d，期望 503", recorder.Code)
	}
	if ct := recorder.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q，期望 JSON", ct)
	}
}
