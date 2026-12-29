package adminhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestAdminDevLoginRequiresEnvGate(t *testing.T) {
	t.Setenv("GOWP_ENABLE_DEV_LOGIN", "")
	if AdminDevLoginEnabled() {
		t.Fatal("未设置 GOWP_ENABLE_DEV_LOGIN=1 时不得开放开发登录")
	}
	t.Setenv("GOWP_ENABLE_DEV_LOGIN", "0")
	if AdminDevLoginEnabled() {
		t.Fatal("GOWP_ENABLE_DEV_LOGIN=0 时不得开放开发登录")
	}
}

func TestHasProxyForwardingHeaders(t *testing.T) {
	for _, name := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-IP"} {
		h := http.Header{}
		h.Set(name, "203.0.113.9")
		if !hasProxyForwardingHeaders(h) {
			t.Errorf("携带 %s 的请求必须被识别为代理转发", name)
		}
	}
	if hasProxyForwardingHeaders(http.Header{}) {
		t.Fatal("干净请求不应被误判为代理转发")
	}
}

func TestAdminLoginPageLangQueryUpdatesCookieAndRedirects(t *testing.T) {
	router := web.New(nil)
	router.GET("/admin/login", (&Handle{}).AdminLoginPage)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/login?lang=en-US", nil)
	req.AddCookie(&http.Cookie{Name: "lang", Value: "zh-CN"})
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("带合法 ?lang= 应 302 写入 cookie 并回到登录页，实际状态码 %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/admin/login" {
		t.Fatalf("重定向目标应为 /admin/login，实际 %q", loc)
	}
	var gotCookie string
	for _, c := range rec.Result().Cookies() {
		if c.Name == "lang" {
			gotCookie = c.Value
		}
	}
	if gotCookie != "en-US" {
		t.Fatalf("应写入 lang=en-US cookie，实际 %q", gotCookie)
	}
}

func TestAdminLoginPageInvalidLangQueryDoesNotRedirectLoop(t *testing.T) {
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { view.AttachScope(c); c.Next() })
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	router.Page().GET("/admin/login", (&Handle{}).AdminLoginPage)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/login?lang=xx-NOPE", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("非法 ?lang= 不应重定向，期望 200，实际状态码 = %d", rec.Code)
	}
}

func TestAuditRedactsLoginProofs(t *testing.T) {
	req := httptest.NewRequest("GET", "/admin/login?OTP=private&challenge_token=private&cf-turnstile-response=private&captcha=private&captcha_id=private&lang=en", nil)
	q := redactQuery(req.URL.Query())
	if strings.Contains(q, "private") || !strings.Contains(q, "lang=en") {
		t.Fatal("登录凭据进入审计")
	}
}
