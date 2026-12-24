package workbenchhttp

import (
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web/webtest"
	"go_wp/public/lang"
	"net/http"
	"net/http/httptest"
	"regexp"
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

func TestInspectorHandleInternalErrorExitsAreControlled(t *testing.T) {
	src := pageLogicSource(t)
	text := string(src)
	start := strings.Index(text, "func (h *Handle) InspectorPanel")
	end := strings.Index(text, "func (h *Handle) OutlineTree")
	if start < 0 || end < start {
		t.Fatal("检查器方法不在 workbench_page.go 里，守卫扫不到出口")
	}
	text = text[start:end]

	var code strings.Builder
	for _, line := range strings.Split(text, "\n") {
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		code.WriteString(line)
		code.WriteString("\n")
	}
	src2 := code.String()
	re := regexp.MustCompile(`facing\.WithStatus\(facing\.New\(([^)]*)\),\s*http\.StatusInternalServerError\)`)
	exits := re.FindAllStringSubmatch(src2, -1)
	if len(exits) == 0 {
		t.Fatal("未扫到任何 500 出口（写法变了？这条守卫已失效）")
	}
	for _, m := range exits {
		if !strings.Contains(m[1], "InternalKey") {
			t.Errorf("500 出口的实参没有走归口取词：%q", m[1])
		}
	}
	if strings.Contains(src2, "uiInternalErr") {
		t.Error("inspector_handle.go 不得再出现 MsgInternalError（裸 key 不能进响应）")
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
