package workbenchhttp

import (
	"context"
	"errors"
	navigationcontract "go_wp/internal/module/navigation/contract"
	workbenchenums "go_wp/internal/module/workbench/enums"
	workbenchservice "go_wp/internal/module/workbench/service"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInspectorNavigationCreateUnassembledKeepsTranslatedMessage(t *testing.T) {

	handle := workbenchModeDeps{}.newHandle()
	router := newWorkbenchErrorProbeRouter(t, handle.InspectorNavigationCreate)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/probe?projectId=p-1", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("未装配能力应是 503，got %d", recorder.Code)
	}
	body := recorder.Body.String()
	if strings.Contains(body, response.InternalKey) {
		t.Fatalf("message 不许是裸 key（前端会原样弹出来）：%s", body)
	}
	if !strings.Contains(body, "系统内部错误") {
		t.Fatalf("message 应是归口译文（缺词条时回落到与 058 zh-CN 词条逐字相同的中文），got %s", body)
	}
}

type failedInspectorNavigation struct {
	navigationcontract.Picker
	err error
}

func (s failedInspectorNavigation) Create(context.Context, *navigationcontract.CreateReq) (*navigationcontract.NavigationResp, error) {
	return nil, s.err
}

func TestInspectorNavigationCreatePreservesServiceFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"业务冲突", workbenchenums.Err(workbenchenums.ErrDetachConfirmRequired), 409},
		{"查询失败", errors.New("SQLSTATE 42P01"), 500},
		{"空结果", nil, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := workbenchModeDeps{}.newHandle()
			h.svc.Link(workbenchservice.WorkbenchLinkDeps{Navigation: failedInspectorNavigation{err: tc.err}})
			router := web.New(nil)
			pageview.InstallOnRouter(router)
			router.JSON().POST("/probe", h.InspectorNavigationCreate)
			req := httptest.NewRequest("POST", "/probe", strings.NewReader("projectId=p-1&title=home&path=%2F&kind=header"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status || strings.Contains(rec.Body.String(), "SQLSTATE") {
				t.Fatalf("状态或错误出口不符合预期: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
