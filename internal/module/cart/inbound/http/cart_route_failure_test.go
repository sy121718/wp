package carthttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestCartPublicAddRejectsNonFormBodyAsParamError(t *testing.T) {
	engine := web.New(nil)
	view.InstallOnRouter(engine)
	engine.Scene("cart").JSON().POST("/api/site/cart/add", NewCartPublicHandle(nil).Add)

	req := httptest.NewRequest(http.MethodPost, "/api/site/cart/add", strings.NewReader(`{"projectId":"p1"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非表单编码应走参数错误 400，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("数据出口应返回 JSON，实际 Content-Type=%q", ct)
	}
	if !strings.Contains(rec.Body.String(), `"code":400`) {
		t.Fatalf("响应体应保留真实状态码：%s", rec.Body.String())
	}
}
