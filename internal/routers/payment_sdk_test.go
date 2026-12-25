package routers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/csp"
	"go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

func TestPaymentSDKPolicyOnlyAppliesToVisitorResponse(t *testing.T) {
	router := web.New(nil)
	router.Use(middleware.SecurityHeadersMiddleware())
	handler := func(c *web.Ctx) { c.WriteHeader(http.StatusOK) }
	router.GET("/", allowVisitorPaymentSDK, handler)
	router.GET("/double", allowVisitorPaymentSDK, allowVisitorPaymentSDK, handler)
	router.GET("/admin", handler)

	for _, tc := range []struct {
		path    string
		visitor bool
	}{
		{"/", true},
		{"/double", true},
		{"/admin", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := httptest.NewRecorder()
			router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if r.Code != http.StatusOK {
				t.Fatalf("请求 %s 返回 %d", tc.path, r.Code)
			}
			policy := r.Header().Get("Content-Security-Policy")
			for _, rule := range []string{
				"script-src 'self' 'unsafe-inline' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com https://js.cartadicreditopay.com;",
				"frame-src 'self' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com",
				"connect-src 'self' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com https://js.cartadicreditopay.com https://api.cartadicreditopay.com",
			} {
				if strings.Contains(policy, rule) != tc.visitor {
					t.Errorf("%s 的 CSP 未按访问面限制 %q：%s", tc.path, rule, policy)
				}
			}
			if strings.Contains(policy, "cdn.jsdelivr.net") {
				t.Errorf("%s 的 CSP 不应出现 cdn.jsdelivr.net：%s", tc.path, policy)
			}
			if tc.visitor {
				if !strings.Contains(policy, "script-src 'self' 'unsafe-inline' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com https://js.cartadicreditopay.com;") {
					t.Errorf("访客面 script-src 应追加支付 SDK 来源：%s", policy)
				}
				want := strings.Replace(csp.VisitorPolicy,
					"script-src 'self' 'unsafe-inline';",
					"script-src 'self' 'unsafe-inline' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com https://js.cartadicreditopay.com;", 1) +
					"; frame-src 'self' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com" +
					"; connect-src 'self' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com https://js.cartadicreditopay.com https://api.cartadicreditopay.com"
				if policy != want {
					t.Errorf("支付路由追加后的完整策略不符:\nwant: %s\ngot:  %s", want, policy)
				}
			} else if strings.Contains(policy, "unsafe-inline") {
				t.Errorf("非访客控制面路由 script-src 不应再含 unsafe-inline：%s", policy)
			}
		})
	}
}
