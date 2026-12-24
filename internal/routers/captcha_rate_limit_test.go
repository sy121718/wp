package routers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/platform"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestCaptchaRouteReturnsExplicitJSONAndRateLimits429(t *testing.T) {
	engine := web.New(nil)
	view.InstallOnRouter(engine)
	p := &platform.Platform{Router: engine, BaseAPI: engine.Group("/api")}
	registerCaptchaRoute(p)

	for i := 1; i <= 10; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/captcha", nil)
		req.Header.Set("Accept", "text/html")
		req.RemoteAddr = "203.0.113.77:1234"
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("第 %d 次请求应为 200，实际 %d: %s", i, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("第 %d 次 Content-Type 应为 JSON，实际 %q", i, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("第 %d 次 Cache-Control 应为 no-store，实际 %q", i, cc)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/captcha", nil)
	req.Header.Set("Accept", "text/html")
	req.RemoteAddr = "203.0.113.77:1234"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("第 11 次请求应被限流为 429，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("429 响应 Content-Type 应为 application/json，实际 %q", ct)
	}
	if rec.Header().Get("X-UI-Action") != "" {
		t.Fatalf("验证码 JSON 路由不应带 X-UI-Action 头: %q", rec.Header().Get("X-UI-Action"))
	}
	var env struct {
		Code    int            `json:"code"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("429 响应不是合法 JSON: %v (%s)", err, rec.Body.String())
	}
	if env.Code != http.StatusTooManyRequests {
		t.Fatalf("429 信封 code 应为 429，实际 %d", env.Code)
	}
	if env.Data != nil {
		if _, ok := env.Data["captcha_id"]; ok {
			t.Fatalf("429 响应不应产生验证码载荷: %+v", env.Data)
		}
	}
}
