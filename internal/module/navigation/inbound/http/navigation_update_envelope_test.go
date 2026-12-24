package navigationhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"

	"go_wp/pkg/web"
)

// 导航写端点按动作拆开：一个端点一种确定协议。
//   /api/navigation/update        表单（基本字段编辑）
//   /api/navigation/move          表单（上移 / 下移）

type envelopeNavigationStub struct {
	navigationcontract.NavigationService
	updateCalls []*navigationdto.UpdateReq
	moveCalls   []*navigationdto.SwapMoveReq
}

func (s *envelopeNavigationStub) Update(_ context.Context, req *navigationdto.UpdateReq) (*navigationdto.NavigationResp, error) {
	s.updateCalls = append(s.updateCalls, req)
	return &navigationdto.NavigationResp{ID: req.ID, Title: "示例"}, nil
}

func (s *envelopeNavigationStub) SwapMove(_ context.Context, req *navigationdto.SwapMoveReq) (*navigationdto.SwapMoveResp, error) {
	s.moveCalls = append(s.moveCalls, req)
	return &navigationdto.SwapMoveResp{Moved: true}, nil
}

func newEnvelopeRouter(t *testing.T, svc navigationcontract.NavigationService) *web.Router {
	t.Helper()
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	router.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	router.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	h := NewHandle(svc, nil, nil)
	router.POST("/api/navigation/update", h.Update)
	router.POST("/api/navigation/move", h.Move)
	return router
}

func envelopeForm(t *testing.T, router *web.Router, values url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/navigation/update", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func postMoveForm(t *testing.T, router *web.Router, values url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/navigation/move", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestNavigationUpdateLegacyUsesForm(t *testing.T) {
	stub := &envelopeNavigationStub{}
	router := newEnvelopeRouter(t, stub)

	rec := envelopeForm(t, router, url.Values{"id": {"nav-2"}, "title": {"关于"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("legacy 表单应 200，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if len(stub.updateCalls) != 1 {
		t.Fatalf("legacy 应调用一次 service.Update，实际 %d", len(stub.updateCalls))
	}
	if got := stub.updateCalls[0]; got.ID != "nav-2" || got.Title == nil || *got.Title != "关于" {
		t.Fatalf("legacy 表单绑定结果不对：%+v", got)
	}

	// 该端点只有标准表单编码一种协议：上传型 multipart 是另一个端点的职责，不在这里兼容。

	for _, tc := range []struct {
		name string
		form url.Values
	}{
		{"缺 id", url.Values{"title": {"没有 id"}}},
		{"空 id", url.Values{"id": {""}}},
		{"空体", url.Values{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(stub.updateCalls)
			rec := envelopeForm(t, router, tc.form)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("应 400，实际 %d body=%s", rec.Code, rec.Body.String())
			}
			if len(stub.updateCalls) != before {
				t.Fatal("required 不满足时不许走到 service")
			}
			if rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Body.String(), `"code":400`) {
				t.Fatalf("失败应返回 Action JSON 400：hdr=%q body=%s", rec.Header().Get("X-UI-Action"), rec.Body.String())
			}
		})
	}
}

func TestNavigationMoveUsesForm(t *testing.T) {
	stub := &envelopeNavigationStub{}
	router := newEnvelopeRouter(t, stub)

	rec := postMoveForm(t, router, url.Values{"id": {"nav-1"}, "dir": {"up"}, "projectId": {"p-1"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("合法 move 应 200，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if len(stub.moveCalls) != 1 {
		t.Fatalf("move 应调用一次 SwapMove，实际 %d", len(stub.moveCalls))
	}
	if got := stub.moveCalls[0]; got.ID != "nav-1" || got.Dir != "up" || got.ProjectID != "p-1" {
		t.Fatalf("move 字段没有逐字送达：%+v", got)
	}

	if rec := postMoveForm(t, router, url.Values{"id": {"nav-2"}, "dir": {"down"}}); rec.Code != http.StatusOK {
		t.Fatalf("缺省 projectId 的 move 应 200，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if got := stub.moveCalls[len(stub.moveCalls)-1]; got.ID != "nav-2" || got.Dir != "down" || got.ProjectID != "" {
		t.Fatalf("表单 move 字段不对（projectId 缺省 = 不校验归属）：%+v", got)
	}

	for _, tc := range []struct {
		name string
		form url.Values
	}{
		{"缺 id", url.Values{"dir": {"up"}}},
		{"缺 dir", url.Values{"id": {"nav-1"}}},
		{"空 id", url.Values{"id": {""}, "dir": {"up"}}},
		{"空体", url.Values{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(stub.moveCalls)
			rec := postMoveForm(t, router, tc.form)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("应 400，实际 %d body=%s", rec.Code, rec.Body.String())
			}
			if len(stub.moveCalls) != before {
				t.Fatal("形状被拒时不许走到 SwapMove")
			}
		})
	}
}

func TestNavigationUpdateRouterRegistersSplitEndpoints(t *testing.T) {
	raw, err := os.ReadFile("navigation_router.go")
	if err != nil {
		t.Fatalf("读 navigation_router.go 失败: %v", err)
	}
	src := string(raw)
	for _, want := range []string{
		`g.POST("/update", handle.Update)`,
		`g.POST("/move", handle.Move)`,
		`g.POST("/sources", handle.CreateFromSource)`,
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("路由必须独立注册：缺少 %s", want)
		}
	}
}
