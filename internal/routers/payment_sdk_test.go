package routers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"go_wp/pkg/middleware"
)

func TestPaymentSDKPolicyOnlyAppliesToVisitorResponse(t *testing.T) {
	router := gin.New()
	router.Use(middleware.SecurityHeadersMiddleware())
	handler := func(c *gin.Context) { c.Status(http.StatusOK) }
	router.GET("/", allowVisitorPaymentSDK, handler)
	router.GET("/admin", handler)

	for _, tc := range []struct {
		path    string
		visitor bool
	}{
		{"/", true},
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
				"script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com https://js.cartadicreditopay.com;",
				"frame-src 'self' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com",
				"connect-src 'self' https://widget.cartadicreditopay.com https://stg-gateway.wintopay.com https://js.cartadicreditopay.com https://api.cartadicreditopay.com",
			} {
				if strings.Contains(policy, rule) != tc.visitor {
					t.Errorf("%s 的 CSP 未按访问面限制 %q：%s", tc.path, rule, policy)
				}
			}
		})
	}
}
