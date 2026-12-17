package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/web"
)

func cspDirective(policy, name string) string {
	for _, directive := range strings.Split(policy, ";") {
		directive = strings.TrimSpace(directive)
		if strings.HasPrefix(directive, name+" ") || directive == name {
			return directive
		}
	}
	return ""
}

func TestSecurityHeadersMiddleware(t *testing.T) {
	engine := web.New(nil)
	engine.Use(SecurityHeadersMiddleware())
	engine.GET("/ok", func(c *web.Ctx) {

		c.SetHeader("X-Powered-By", "go_wp/test")
		c.WriteHeader(http.StatusOK)
	})

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ok", nil))

	if got := recorder.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options 必须为 SAMEORIGIN（DENY 会破坏构建器同源 iframe）: got=%q", got)
	}
	if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options 未生效: got=%q", got)
	}
	if got := recorder.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Fatalf("Referrer-Policy 未生效: got=%q", got)
	}
	csp := recorder.Header().Get("Content-Security-Policy")
	for _, directive := range []string{
		"default-src 'self'",
		"script-src 'self' 'unsafe-inline'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob: https:",
		"media-src 'self' blob: https:",
		"font-src 'self' data:",
		"object-src 'none'",
		"frame-ancestors 'self'",
		"base-uri 'self'",
	} {
		if cspDirective(csp, strings.Fields(directive)[0]) != directive {
			t.Fatalf("CSP 指令不符: want=%q policy=%s", directive, csp)
		}
	}
	if got := cspDirective(csp, "script-src"); got != "script-src 'self' 'unsafe-inline'" {
		t.Fatalf("全局 script-src 不得放行外部来源（第三方脚本来源只能按路由追加）: got=%q", got)
	}
	if strings.Contains(csp, "cdn.jsdelivr.net") {
		t.Fatalf("全局 CSP 不应再放行 cdn.jsdelivr.net: policy=%s", csp)
	}
	if got := recorder.Header().Get("X-Powered-By"); got != "" {
		t.Fatalf("X-Powered-By 应被防御性删除: got=%q", got)
	}
}
