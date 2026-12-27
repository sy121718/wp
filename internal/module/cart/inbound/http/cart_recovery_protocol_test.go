package carthttp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// TestCartRecoveryFragmentProtocol 验证真实 Go Fragment 路由协议（无隔离库，测绑定拒绝 HTML 错误片段）：
// 弃购召回券与挽回邮件均为 Fragment().POST 路由，缺参失败时必须返回 400 + text/html 且不含 X-UI-Action。
// 注：成功落库/发信路径需隔离库，本单测不连库。
func TestCartRecoveryFragmentProtocol(t *testing.T) {
	router := web.New(nil)
	pageview.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	h := &CartAdminHandle{}
	g := router.Group("/admin").Page()
	g.SuccessFragment().POST("/cart/abandoned/coupon", h.RecoveryCoupon)
	g.POST("/cart/abandoned/email", h.RecoveryEmail)
	g.POST("/cart/abandoned/note", h.RecoveryNote)
	g.Fragment().GET("/cart/abandoned/logs", h.RecoveryLogsDrawer)
	if err := g.BindViews(); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/admin/cart/abandoned/coupon", "/admin/cart/abandoned/email"} {
		t.Run(path, func(t *testing.T) {
			form := url.Values{}
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("期望 400，实际 %d，body=%s", rec.Code, rec.Body.String())
			}
			if strings.HasSuffix(path, "/email") {
				if rec.Header().Get("X-UI-Action") != "1" || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
					t.Fatalf("邮件序列操作必须返回Action: %s", rec.Body.String())
				}
				return
			}
			if rec.Header().Get("X-UI-Action") != "" {
				t.Fatalf("Fragment 路由不应返回 X-UI-Action，实际 %q", rec.Header().Get("X-UI-Action"))
			}
			if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("期望 text/html Content-Type，实际 %q", rec.Header().Get("Content-Type"))
			}
			if strings.TrimSpace(rec.Body.String()) == "" {
				t.Fatalf("Fragment 错误片段不应为空")
			}
		})
	}

	t.Run("/admin/cart/abandoned/note-action", func(t *testing.T) {
		form := url.Values{}
		req := httptest.NewRequest(http.MethodPost, "/admin/cart/abandoned/note", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
			t.Fatalf("期望 400/422，实际 %d，body=%s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("X-UI-Action") != "1" {
			t.Fatalf("Action 路由必须返回 X-UI-Action: 1，实际 %q", rec.Header().Get("X-UI-Action"))
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("Action 路由期望 application/json，实际 %q", rec.Header().Get("Content-Type"))
		}
	})

	t.Run("/admin/cart/abandoned/logs-fragment", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/cart/abandoned/logs", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("缺参期望 400，实际 %d，body=%s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("Fragment 路由期望 text/html，实际 %q", rec.Header().Get("Content-Type"))
		}
	})
}
