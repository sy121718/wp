package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/csp"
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
	if got := cspDirective(csp, "form-action"); got != "" {
		t.Fatalf("访客面 CSP 语义保持不变，不应新增 form-action: %q", got)
	}
}

func TestControlPlanePolicyDropsUnsafeInline(t *testing.T) {
	engine := web.New(nil)
	engine.Use(SecurityHeadersMiddleware())
	engine.GET("/admin", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	engine.GET("/workbench", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	engine.GET("/admin/products", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	engine.GET("/admin/mail/templates/editor", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	engine.GET("/workbench/preview", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })

	for _, path := range []string{"/admin", "/workbench", "/admin/products"} {
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		csp := recorder.Header().Get("Content-Security-Policy")
		if strings.Contains(csp, "unsafe-inline") {
			t.Fatalf("%s 控制面 CSP 仍含 unsafe-inline: %s", path, csp)
		}
		for _, directive := range []string{
			"default-src 'self'",
			"object-src 'none'",
			"base-uri 'self'",
			"form-action 'self'",
			"frame-ancestors 'self'",
		} {
			if cspDirective(csp, strings.Fields(directive)[0]) != directive {
				t.Fatalf("%s CSP 缺少/错配指令 %q: %s", path, directive, csp)
			}
		}
		if !strings.Contains(cspDirective(csp, "script-src"), "'nonce-") || !strings.Contains(cspDirective(csp, "style-src"), "'nonce-") {
			t.Fatalf("%s 控制面 CSP 应带请求级 nonce: %s", path, csp)
		}
		if !strings.HasPrefix(cspDirective(csp, "script-src"), "script-src 'self' ") ||
			!strings.HasPrefix(cspDirective(csp, "style-src"), "style-src 'self' ") {
			t.Fatalf("%s 控制面 script-src/style-src 应只允许 self 与 nonce: %s", path, csp)
		}
	}

	// 邮件模板编辑器父页需要承载 srcdoc 邮件 HTML（内联样式为主），
	// 样式策略显式放宽但脚本仍只允许 'self'。
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/mail/templates/editor", nil))
	mailParent := rec.Header().Get("Content-Security-Policy")
	if cspDirective(mailParent, "script-src") != "script-src 'self'" {
		t.Fatalf("邮件模板编辑器父页 script-src 应为 'self': %s", mailParent)
	}
	if cspDirective(mailParent, "style-src") != "style-src 'self' 'unsafe-inline'" {
		t.Fatalf("邮件模板编辑器父页需要放行 srcdoc 邮件内联样式: %s", mailParent)
	}

	// 编辑器预览文档与发布产物共用 document.html 与组件模板，策略沿用访客面，
	// 避免改动破坏确定性产物字节。
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workbench/preview", nil))
	if got := rec.Header().Get("Content-Security-Policy"); got != csp.VisitorPolicy {
		t.Fatalf("预览文档应沿用访客策略: %s", got)
	}
}

func TestControlPlaneReportOnlyKeepsLoosePolicy(t *testing.T) {
	engine := web.New(nil)
	engine.Use(SecurityHeadersMiddleware(WithCSPReportOnly(true)))
	engine.GET("/admin", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if csp := recorder.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "unsafe-inline") {
		t.Fatalf("Report-Only 灰度期强制头仍应是既有宽松策略: %s", csp)
	}
	reportOnly := recorder.Header().Get("Content-Security-Policy-Report-Only")
	if reportOnly == "" || strings.Contains(reportOnly, "unsafe-inline") {
		t.Fatalf("Report-Only 头应输出收紧策略: %q", reportOnly)
	}
}

func TestTurnstileLimitedToLoginDocument(t *testing.T) {
	const origin = "https://challenges.cloudflare.com"
	for _, enabled := range []bool{false, true} {
		for _, report := range []bool{false, true} {
			engine := web.New(nil)
			engine.Use(SecurityHeadersMiddleware(WithLoginTurnstile(enabled), WithCSPReportOnly(report)))
			handler := func(c *web.Ctx) { c.WriteHeader(http.StatusOK) }
			engine.GET("/admin/login", handler)
			engine.GET("/admin/security", handler)
			engine.POST("/api/admin/login", handler)
			for _, tc := range []struct{ method, path string }{{"GET", "/admin/login"}, {"GET", "/admin/security"}, {"POST", "/api/admin/login"}} {
				w := httptest.NewRecorder()
				engine.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
				if w.Code != http.StatusOK {
					t.Fatalf("%s: %d", tc.path, w.Code)
				}
				for _, key := range []string{"Content-Security-Policy", "Content-Security-Policy-Report-Only"} {
					policy := w.Header().Get(key)
					want := enabled && tc.path == "/admin/login" && (report || key == "Content-Security-Policy")
					for _, name := range []string{"script-src", "frame-src"} {
						if strings.Contains(cspDirective(policy, name), origin) != want {
							t.Fatalf("%s %s %s enabled=%v report=%v: %s", tc.path, key, name, enabled, report, policy)
						}
					}
				}
			}
		}
	}
}
