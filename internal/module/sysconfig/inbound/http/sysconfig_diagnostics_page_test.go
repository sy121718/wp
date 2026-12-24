package sysconfighttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	"go_wp/internal/module/sysconfig/outbound/runstat"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/lifecycle"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
	"go_wp/public/test/support"
)

type fakeDiagnostics struct {
	resp *sysconfigdto.DiagnosticsPageResp
}

func (f fakeDiagnostics) Snapshot(context.Context) *sysconfigdto.DiagnosticsPageResp { return f.resp }

func serveDiagnostics(t *testing.T, handle *sysconfighttp.AdminHandle) *httptest.ResponseRecorder {
	t.Helper()
	engine := web.New(nil)
	engine.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	pageview.InstallOnRouter(engine)
	engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	engine.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	engine.Scene("sysconfig").GET("/admin/system/diagnostics", handle.DiagnosticsPage).Page(sysconfighttp.DiagnosticsPageTemplate)
	if err := engine.Group("/admin/system/diagnostics").BindViews(); err != nil {
		t.Fatal(err)
	}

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
		"<span>Runtime</span>",
		"<span>Cache</span>",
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

func TestDiagnosticsFlightRecorderSectionAndCapture(t *testing.T) {
	svc := newDiagnosticsService(t)
	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
	diag := runstat.New(runstat.Deps{
		FlightRecorder: func() (lifecycle.FlightRecorderStatus, bool) {
			return lifecycle.FlightRecorderStatus{
				Enabled:      true,
				Dir:          "public/logs/traces",
				SnapshotCnt:  2,
				LastSnapshot: "trace-20261206T150000.000Z-slow-http.trace",
				LastCapture:  now,
			}, true
		},
	})

	rec := serveDiagnostics(t, sysconfighttp.NewAdminHandle(svc, diag))
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码应为 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"<span>FlightRecorder</span>", "public/logs/traces", "trace-20261206T150000.000Z-slow-http.trace"} {
		if !strings.Contains(body, want) {
			t.Fatalf("诊断页缺少 FlightRecorder 状态 %q：\n%s", want, body)
		}
	}

	// 验证手动抓拍：未登录 403、仅挂 superadmin 角色但非超管（is_admin!=1）403，真实超管（is_admin==1）200 且仅返回文件名，冷却中 429。
	actor.SetRoleCodesProvider(func(_ context.Context, uid string) ([]string, error) {
		if uid == "2" {
			return []string{"superadmin"}, nil
		}
		return nil, nil
	})
	t.Cleanup(func() { actor.SetRoleCodesProvider(nil) })

	fr, err := lifecycle.NewFlightRecorder(lifecycle.FlightRecorderOptions{
		Dir:      t.TempDir(),
		Cooldown: time.Hour,
		Now:      func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := fr.Start(); err != nil {
		t.Fatal(err)
	}
	defer fr.Stop()

	handle := sysconfighttp.NewAdminHandle(svc, diag)
	handle.SetTraceCapture(fr.Capture)
	handle.SetSuperAdminChecker(func(_ context.Context, uid uint64) (bool, error) {
		return uid == 1, nil
	})

	engine := web.New(nil)
	pageview.InstallOnRouter(engine)
	engine.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	engine.Scene("sysconfig").JSON().POST("/admin/system/diagnostics/capture", handle.DiagnosticsCapture)

	reqEditor := httptest.NewRequest(http.MethodPost, "/admin/system/diagnostics/capture", nil)
	engine.ServeHTTP(httptest.NewRecorder(), reqEditor) // 未登录 userID=0 应拒绝
	recEditor := httptest.NewRecorder()
	engine.Scene("sysconfig").JSON().POST("/as-editor", func(c *web.Ctx) { c.Set("user_id", int64(2)); c.Next() }, handle.DiagnosticsCapture)
	engine.ServeHTTP(recEditor, httptest.NewRequest(http.MethodPost, "/as-editor", nil))
	if recEditor.Code != http.StatusForbidden {
		t.Fatalf("非超管抓拍应返回 403，实际 %d", recEditor.Code)
	}

	engine.Scene("sysconfig").JSON().POST("/as-superadmin", func(c *web.Ctx) { c.Set("user_id", int64(1)); c.Next() }, handle.DiagnosticsCapture)
	recOK := httptest.NewRecorder()
	engine.ServeHTTP(recOK, httptest.NewRequest(http.MethodPost, "/as-superadmin", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("超管首次抓拍应成功 200，实际 %d: %s", recOK.Code, recOK.Body.String())
	}
	var payload struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(recOK.Body.Bytes(), &payload); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	snap := payload.Data["snapshot"]
	if !strings.HasPrefix(snap, "trace-") || strings.Contains(snap, "/") {
		t.Fatalf("只应返回 trace 文件名而非路径，实际 %q", snap)
	}

	recCooldown := httptest.NewRecorder()
	engine.ServeHTTP(recCooldown, httptest.NewRequest(http.MethodPost, "/as-superadmin", nil))
	if recCooldown.Code != http.StatusTooManyRequests {
		t.Fatalf("冷却期内重复抓拍应返回 429，实际 %d: %s", recCooldown.Code, recCooldown.Body.String())
	}
}
