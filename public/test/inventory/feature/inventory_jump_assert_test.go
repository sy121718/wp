package feature

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// assertInventoryJump 核对库存写端点的统一出口：成功与失败都返回 Action JSON（X-UI-Action: 1），
// 两条都不由后端控制导航。
func assertInventoryJump(t *testing.T, rec *httptest.ResponseRecorder, state string, wants ...string) {
	t.Helper()
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("写响应不得给 Location（导航在前端），实际 %q", loc)
	}
	if nav := rec.Header().Get("HX-Redirect"); nav != "" {
		t.Fatalf("写响应不得给 HX-Redirect（导航在前端），实际 %q", nav)
	}
	if rec.Header().Get("X-UI-Action") != "1" {
		t.Fatalf("写响应 X-UI-Action = %q，want 1（body=%s）", rec.Header().Get("X-UI-Action"), rec.Body.String())
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("写响应 Content-Type = %q，want application/json", ct)
	}
	body := rec.Body.String()
	if state == "ok" {
		if rec.Code != http.StatusOK {
			t.Fatalf("成功应为 200 + Action JSON，实际 %d：%s", rec.Code, body)
		}
		if !strings.Contains(body, `"code":200`) {
			t.Fatalf("成功应回 Action JSON code=200：%s", body)
		}
		return
	}
	if rec.Code < 400 || rec.Code >= 600 {
		t.Fatalf("失败应为 4xx/5xx + Action JSON，实际 %d：%s", rec.Code, body)
	}
	if !strings.Contains(body, `"message"`) {
		t.Fatalf("失败应回 Action 错误 JSON：%s", body)
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("响应缺少 %q：%s", want, body)
		}
	}
}
