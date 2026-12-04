package sysconfighttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/internal/templates"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/public/test/support"
)

type fakeDiagnostics struct {
	resp *sysconfigdto.DiagnosticsPageResp
}

func (f fakeDiagnostics) Snapshot(context.Context) *sysconfigdto.DiagnosticsPageResp { return f.resp }

func serveDiagnostics(t *testing.T, handle *sysconfighttp.AdminHandle) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.HTMLRender = templates.NewJetHTMLRender("../../../../templates", true)
	engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	engine.Use(func(c *gin.Context) { text.AttachScope(c); c.Next() })
	engine.GET("/admin/system/diagnostics", handle.DiagnosticsPage)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/system/diagnostics", nil))
	return rec
}

func newDiagnosticsService(t *testing.T) *sysconfigservice.Service {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	if db == nil {
		t.Skip("本地 PostgreSQL 不可用，跳过")
	}
	return sysconfigservice.NewService(db, nil)
}

func TestDiagnosticsPageRendersSections(t *testing.T) {
	svc := newDiagnosticsService(t)
	diag := fakeDiagnostics{resp: &sysconfigdto.DiagnosticsPageResp{
		Sections: []sysconfigdto.DiagnosticsSection{
			{
				Title:  "Runtime",
				Status: "ok",
				Metrics: []sysconfigdto.DiagnosticsMetric{
					{Label: "Go", Value: "go1.27.4"},
					{Label: "Goroutines", Value: "12"},
				},
			},
			{Title: "Cache", Status: "not_enabled"},
		},
	}}

	rec := serveDiagnostics(t, sysconfighttp.NewAdminHandle(svc, diag))
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码应为 200，实际 %d：%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	for _, want := range []string{
		"<h2>Runtime</h2>",
		"<h2>Cache</h2>",
		"go1.27.4",
		"Goroutines",
		"badge-success",
		"未启用",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("页面缺少 %q：\n%s", want, body)
		}
	}
}

func TestDiagnosticsPageWithoutReaderShowsEmptyState(t *testing.T) {
	svc := newDiagnosticsService(t)

	rec := serveDiagnostics(t, sysconfighttp.NewAdminHandle(svc))
	if rec.Code != http.StatusOK {
		t.Fatalf("未接线时也应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "暂无指标") {
		t.Fatalf("未接线时应显示空态：\n%s", rec.Body.String())
	}
}
