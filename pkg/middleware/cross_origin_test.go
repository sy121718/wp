package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/web"
)

func TestCrossOriginProtectionMiddleware(t *testing.T) {
	mw, err := CrossOriginProtectionMiddleware(CrossOriginConfig{
		TrustedOrigins: []string{"https://trusted.example.com"},
		BypassPatterns: []string{"/api/webhook/pay"},
	})
	if err != nil {
		t.Fatalf("构造 CrossOriginProtectionMiddleware 失败: %v", err)
	}

	r := web.New(nil)
	r.Use(mw)
	r.POST("/admin/save", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	r.GET("/admin/list", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	r.POST("/api/webhook/pay", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })

	t.Run("跨站非安全请求返回403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://app.local/admin/save", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "https://evil.example.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("跨站 POST 期望 403，实际 %d", rec.Code)
		}
	})

	t.Run("同站请求放行", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://app.local/admin/save", nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("同站 POST 期望 200，实际 %d", rec.Code)
		}
	})

	t.Run("可信源放行", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://app.local/admin/save", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "https://trusted.example.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("可信源 POST 期望 200，实际 %d", rec.Code)
		}
	})

	t.Run("豁免回调路径放行", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "http://app.local/api/webhook/pay", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "https://psp.example.com")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("豁免回调 POST 期望 200，实际 %d", rec.Code)
		}
	})

	t.Run("安全方法GET放行", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://app.local/admin/list", nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET 期望 200，实际 %d", rec.Code)
		}
	})
}
