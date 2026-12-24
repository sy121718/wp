package feature

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admindto "go_wp/internal/module/admin/dto"
	adminhttp "go_wp/internal/module/admin/inbound/http"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/internal/templates"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestAuditReportAndExport(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	svc := adminservice.NewService(db)
	h := adminhttp.NewHandle(svc)
	r := web.New(nil)
	r.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	view.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) { jet.AttachScope(c); c.Next() })
	const path = "/admin/system/audit-logs"
	r.GET(path, h.AuditLogsPage).Page("admin/system/audit_logs.html")
	r.Stream().GET(path+"/export", h.AuditLogsExport)
	if err := r.Group(path).BindViews(); err != nil {
		t.Fatal(err)
	}
	pid := uuid.NewString()
	now := time.Now()
	var settings []adminmodel.SettingAuditLogEntity
	for i := 0; i < 21; i++ {
		settings = append(settings, adminmodel.SettingAuditLogEntity{ID: uuid.NewString(), ProjectID: &pid, Module: "admin", SettingKey: fmt.Sprintf("audit-setting-%02d", i), CreateTime: now.Add(time.Duration(i) * time.Second)})
	}
	if err := db.Create(&settings).Error; err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := 0; i < 4; i++ {
		id := uuid.NewString()
		ids = append(ids, id)
		if err := db.Create(&adminmodel.AuditLogEntity{ID: id, Method: "POST", Module: "admin", Path: fmt.Sprintf("/audit-operation-%d", i), StatusCode: 200, CreateTime: now.Add(time.Duration(i) * time.Second)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	get := func(query string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+query, nil))
		if rec.Code != want {
			t.Fatalf("query=%s status=%d body=%.260s", query, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	const warning = `class="badge badge-warning" role="alert"`
	for _, tc := range []struct {
		query, show, hide string
		warn              bool
	}{
		{"?setPage=99&projectId=" + pid, "audit-setting-00", "audit-setting-20", false},
		{"?tab=OPS&setPage=2&limit=2&page=99", "/audit-operation-0", "/audit-operation-3", false},
		{"?setKeyword=audit-setting-05&project=" + pid + "&projectId=bad", "audit-setting-05", "audit-setting-06", false},
		{"?ids=invalid&tab=settings", "audit-setting-20", "/audit-operation-0", true},
		{"?project=invalid&tab=ops", "/audit-operation-3", "audit-setting-20", true},
		{"?project=invalid&tab=settings", warning, "audit-setting-20", true},
	} {
		body := get(tc.query, 200)
		if !strings.Contains(body, tc.show) || strings.Contains(body, tc.hide) || strings.Contains(body, warning) != tc.warn {
			t.Errorf("query=%s show=%v hide=%v warn=%v", tc.query, strings.Contains(body, tc.show), strings.Contains(body, tc.hide), strings.Contains(body, warning))
		}
	}
	query := "?method=%20post%20&ids=" + ids[0] + "," + ids[1] + "&ids=" + ids[2]
	for _, body := range []string{get(query, 200), get("/export"+query+"&format=json&fields=path", 200)} {
		for i := 0; i < 4; i++ {
			if strings.Contains(body, fmt.Sprintf("/audit-operation-%d", i)) != (i < 3) {
				t.Fatalf("页面和导出筛选不一致：i=%d %.180s", i, body)
			}
		}
	}
	get("/export?ids=invalid&format=json", 400)
	// 只注入一类表的查询故障，另一侧的分页行必须照常可用。
	var failTable string
	cb := db.Callback().Query()
	if err := cb.Before("gorm:query").Register("test:audit_failure", func(tx *gorm.DB) {
		if tx.Statement.Table == failTable {
			tx.AddError(errors.New("audit test failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer cb.Remove("test:audit_failure")
	for _, failTable = range []string{"sys_audit_logs", "setting_audit_logs"} {
		report := svc.AuditReport(t.Context(), &admindto.AuditReportQuery{})
		failOps := failTable == "sys_audit_logs"
		if report.OpsFailed != failOps || report.SetsFailed == failOps ||
			(failOps && len(report.Sets.Rows) != 20) || (!failOps && len(report.Ops.Rows) != 4) {
			t.Fatalf("单侧查询失败错误地影响另一侧 %s：ops=%v sets=%v", failTable, report.OpsFailed, report.SetsFailed)
		}
	}
}
