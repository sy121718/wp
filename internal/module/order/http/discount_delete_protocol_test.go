package orderhttp

import (
	"context"
	orderservice "go_wp/internal/module/order/service"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type stubDiscountOrderSvc struct {
	*orderservice.Service
	deleteErr error
	gotProj   string
	gotID     string
}

func (s *stubDiscountOrderSvc) DeleteDiscountRule(_ context.Context, projectID, id string) error {
	s.gotProj = projectID
	s.gotID = id
	return s.deleteErr
}

// TestDiscountRuleDeleteActionProtocol 验证真实 Go 路由层与真实 Handle.DiscountRuleDelete 的 Action 协议输出：
// 1. 成功路径返回 HTTP 200 + X-UI-Action: 1 + JSON {code: 200, message}；
// 2. 业务拒绝路径（422）返回 HTTP 422 + X-UI-Action: 1 + JSON {code: 422, message}。
// 注：真实数据库删除与权限中间件（Casbin）需隔离库环境，本单测使用桩服务验证控制器+路由器协议出口。
func TestDiscountRuleDeleteActionProtocol(t *testing.T) {
	cases := []struct {
		name       string
		serviceErr error
		wantStatus int
	}{
		{"成功返回200与X-UI-Action", nil, http.StatusOK},
		{"业务拒绝返回422与X-UI-Action", facing.WithStatus(facing.NewMessage("ordDiscNotFound", "规则不存在"), http.StatusUnprocessableEntity), http.StatusUnprocessableEntity},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubDiscountOrderSvc{deleteErr: tc.serviceErr}
			router := web.New(nil)
			pageview.InstallOnRouter(router)
			router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

			h := newOrderTestHandle(stub)
			router.POST("/admin/discounts/delete", h.DiscountRuleDelete)

			form := url.Values{"projectId": {"p1"}, "id": {"rule-101"}}
			req := httptest.NewRequest(http.MethodPost, "/admin/discounts/delete", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if stub.gotProj != "p1" || stub.gotID != "rule-101" {
				t.Fatalf("控制器未透传真实表单参数：got=(%q,%q)", stub.gotProj, stub.gotID)
			}
			if rec.Code != tc.wantStatus {
				t.Fatalf("期望 HTTP %d，实际 %d，body=%s", tc.wantStatus, rec.Code, rec.Body.String())
			}
			if rec.Header().Get("X-UI-Action") != "1" {
				t.Fatalf("期望响应头 X-UI-Action: 1，实际 %q", rec.Header().Get("X-UI-Action"))
			}
			if !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("期望 JSON Content-Type，实际 %q", rec.Header().Get("Content-Type"))
			}
			var payload struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("解析 Action JSON 失败：%v，body=%s", err, rec.Body.String())
			}
			if payload.Code != tc.wantStatus || strings.TrimSpace(payload.Message) == "" {
				t.Fatalf("Action 回执非法：status=%d payload=%+v", rec.Code, payload)
			}
		})
	}
}
