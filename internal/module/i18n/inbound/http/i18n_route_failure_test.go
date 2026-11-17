package i18nhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
)

func TestI18nEntryWriteRejectsMissingActionAsHTMLFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.HTMLRender = templates.NewJetHTMLRender("../../../../templates", true)
	engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	engine.POST("/i18n/save", pageview.HTMLFragment, NewHandle().I18nEntryWrite)

	req := httptest.NewRequest(http.MethodPost, "/i18n/save", strings.NewReader("key=x&lang=zh-CN&value=y"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺少 action 应走参数错误 400，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("HTML 路由失败应返回 HTML，实际 Content-Type=%q", ct)
	}
	if !strings.Contains(rec.Body.String(), "data-ui-error") {
		t.Fatalf("失败片段缺少 data-ui-error：%s", rec.Body.String())
	}
}
