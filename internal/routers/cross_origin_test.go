package routers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

func TestCrossOriginProtectionMiddlewareOnRouter(t *testing.T) {
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) {
		text.AttachScope(c)
		c.Next()
	})
	router.Use(buildCrossOriginProtectionMiddleware())

	router.JSON().POST("/api/write", func(c *web.Ctx) {
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "ok"})
	})
	router.Fragment().POST("/admin/write", func(c *web.Ctx) {
		c.HTML(http.StatusOK, "shared/ok", nil)
	})
	router.JSON().POST("/api/site/payments/webhook/{projectId}/{channelCode}", func(c *web.Ctx) {
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "webhook-ok"})
	})
	router.POST("/analytics/collect", func(c *web.Ctx) {
		c.WriteHeader(http.StatusNoContent)
	})
	router.POST("/api/v1/products", func(c *web.Ctx) {
		c.JSON(http.StatusOK, map[string]any{"code": 200, "message": "openapi-ok"})
	})

	t.Run("跨站 POST 拦截 JSON 路由并返回 403 信封", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/api/write", strings.NewReader("{}"))
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "https://evil.example")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("期望 403，实际 %d: %s", rec.Code, rec.Body.String())
		}
		var env map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("JSON 协议路由应返回合法 JSON 403 信封：%v (%s)", err, rec.Body.String())
		}
	})

	t.Run("同站 POST 放行", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/api/write", strings.NewReader("{}"))
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("同站 POST 应放行，实际 %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("豁免的外部机器端点不被跨站头误杀", func(t *testing.T) {
		cases := []struct {
			path string
			code int
		}{
			{"/api/site/payments/webhook/proj-1/stripe", http.StatusOK},
			{"/analytics/collect", http.StatusNoContent},
			{"/api/v1/products", http.StatusOK},
		}
		for _, tc := range cases {
			req := httptest.NewRequest(http.MethodPost, "http://example.com"+tc.path, strings.NewReader("{}"))
			req.Header.Set("Sec-Fetch-Site", "cross-site")
			req.Header.Set("Origin", "https://partner.example")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.code {
				t.Fatalf("路径 %s 期望放行状态码 %d，实际 %d (%s)", tc.path, tc.code, rec.Code, rec.Body.String())
			}
		}
	})

	// 确保中间件与 CrossOriginConfig 类型保持可用。
	if _, err := mw.CrossOriginProtectionMiddleware(mw.CrossOriginConfig{
		BypassPatterns: crossOriginBypassPatterns,
	}); err != nil {
		t.Fatalf("构造中间件失败: %v", err)
	}
}
