package middleware

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

func TestRedactRequestPath(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{"追踪打开", "/_t/o/secret-token", "/_t/o/:token"},
		{"追踪点击", "/_t/c/secret-token", "/_t/c/:token"},
		{"追踪退订", "/_t/u/secret-token", "/_t/u/:token"},
		{"偏好中心", "/_t/p/secret-token", "/_t/p/:token"},
		{"偏好确认", "/_t/v/secret-token", "/_t/v/:token"},
		{"尾斜杠仍脱敏", "/_t/o/secret-token/", "/_t/o/:token/"},
		{"入站回调", "/webhooks/mail/account-secret", "/webhooks/mail/:token"},
		{"普通路径原样", "/admin/products/42", "/admin/products/42"},
		{"根路径原样", "/", "/"},
		{"缺少令牌段原样", "/webhooks/mail", "/webhooks/mail"},
		{"追踪缺少令牌段原样", "/_t/o", "/_t/o"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactRequestPath(tc.path); got != tc.want {
				t.Fatalf("redactRequestPath(%q) = %q，期望 %q", tc.path, got, tc.want)
			}
		})
	}
}

func initRequestLogCaptureForTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := logger.Init(logger.Config{BaseDir: dir, Level: "info"}); err != nil {
		t.Fatalf("初始化 logger 失败: %v", err)
	}
	t.Cleanup(func() {
		_ = logger.Init(logger.Config{BaseDir: t.TempDir()})
	})
	return dir
}

func readHTTPRequestLogs(t *testing.T, dir string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "http", "*.log"))
	if err != nil {
		t.Fatalf("查找 http 日志失败: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("http 场景没有日志文件")
	}
	var b strings.Builder
	for _, f := range matches {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("读日志 %s 失败: %v", f, err)
		}
		b.Write(data)
	}
	if b.Len() == 0 {
		t.Fatal("http 日志为空")
	}
	return b.String()
}

func TestRequestLogUsesMatchedRoutePattern(t *testing.T) {
	dir := initRequestLogCaptureForTest(t)
	r := web.New(nil)
	r.Use(RequestLogCaptureMiddleware(true))
	ok := func(c *web.Ctx) { c.WriteHeader(http.StatusOK) }
	r.GET("/_t/o/:token", ok)
	r.POST("/webhooks/mail/:accountToken", ok)
	r.GET("/health", ok)

	const trackingToken = "route-tracking-secret-9f3a"
	const webhookToken = "route-webhook-secret-4c7d"
	const querySecret = "query-secret-2b8e"

	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/_t/o/"+trackingToken+"?token="+querySecret, nil),
		httptest.NewRequest(http.MethodPost, "/webhooks/mail/"+webhookToken, nil),
		httptest.NewRequest(http.MethodGet, "/health", nil),
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s 状态码 = %d，期望 200", req.Method, req.URL.Path, rec.Code)
		}
	}

	logs := readHTTPRequestLogs(t, dir)
	for _, secret := range []string{trackingToken, webhookToken, querySecret} {
		if strings.Contains(logs, secret) {
			t.Errorf("日志泄漏明文 %q：\n%s", secret, logs)
		}
	}
	if !strings.Contains(logs, `"path":"/_t/o/:token"`) {
		t.Errorf("命中路由后 path 应为路由模式 /_t/o/:token：\n%s", logs)
	}
	if !strings.Contains(logs, `"path":"/webhooks/mail/:accountToken"`) {
		t.Errorf("命中路由后 path 应为路由模式 /webhooks/mail/:accountToken：\n%s", logs)
	}
	if !strings.Contains(logs, `"path":"/health"`) {
		t.Errorf("普通静态路径应保留：\n%s", logs)
	}
	if !strings.Contains(logs, `"query":"token=%5Bredacted%5D"`) {
		t.Errorf("query 脱敏逻辑应保持：\n%s", logs)
	}
	if strings.Contains(logs, `"path":"/_t/o/`+trackingToken) {
		t.Errorf("命中路由后仍记录了原始路径：\n%s", logs)
	}
}

func TestRequestLogRedactsTokenPathsWithoutMatchedRoute(t *testing.T) {
	dir := initRequestLogCaptureForTest(t)
	r := web.New(nil)
	r.Use(RequestLogCaptureMiddleware(true))
	r.GET("/health", func(c *web.Ctx) { c.WriteHeader(http.StatusOK) })

	const trackingToken = "fallback-tracking-secret-b71c"
	const webhookToken = "fallback-webhook-secret-2d8e"
	const readablePath = "/docs/getting-started"

	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/_t/o/" + trackingToken, http.StatusNotFound},
		{http.MethodPost, "/webhooks/mail/" + webhookToken, http.StatusNotFound},
		{http.MethodGet, readablePath, http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Fatalf("%s %s 状态码 = %d，期望 %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}

	logs := readHTTPRequestLogs(t, dir)
	if strings.Contains(logs, trackingToken) || strings.Contains(logs, webhookToken) {
		t.Errorf("未匹配路由的令牌明文进了日志：\n%s", logs)
	}
	if !strings.Contains(logs, `"path":"/_t/o/:token"`) {
		t.Errorf("未匹配追踪路径应回退为 /_t/o/:token：\n%s", logs)
	}
	if !strings.Contains(logs, `"path":"/webhooks/mail/:token"`) {
		t.Errorf("未匹配回调路径应回退为 /webhooks/mail/:token：\n%s", logs)
	}
	if !strings.Contains(logs, `"path":"`+readablePath+`"`) {
		t.Errorf("普通路径应保留可读信息：\n%s", logs)
	}
}

func TestRedactLoginProofs(t *testing.T) {
	query := redactRawQuery("OTP=private&challenge_token=private&cf-turnstile-response=private&captcha=private&captcha_id=private&lang=en")
	if strings.Contains(query, "private") || !strings.Contains(query, "lang=en") {
		t.Fatal("登录凭据脱敏不完整")
	}
}
