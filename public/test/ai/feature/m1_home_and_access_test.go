package feature

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/public/test/support"
)

// TestM1_HomeTabsAndPreferences 验证 H01–H05：系统默认、个人偏好优先、记住上次按站点隔离、概览移除旧大问答卡。
func TestM1_HomeTabsAndPreferences(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	// H01: sysconfig AI 默认策略出厂为 overview / standard / external_paid=false / max_auto_revisions=3。
	sysSvc := sysconfigservice.NewService(db, nil)
	defs, err := sysSvc.AIWorkbenchDefaults(ctx)
	if err != nil {
		t.Fatalf("AIWorkbenchDefaults failed: %v", err)
	}
	if defs.DefaultHomeTab != "overview" || defs.SEODefaultMode != "standard" || defs.SEOExternalPaidEnabled || defs.MaxAutoRevisions != 3 {
		t.Fatalf("unexpected defaults: %+v", defs)
	}
	if _, err := sysconfigservice.PrepareGroupUpdate(ctx, sysSvc, nil, "zh-CN", sysconfigcontract.GroupAI, map[string]any{
		sysconfigcontract.KeyAIDefaultHomeTab: "ai",
	}); err != nil {
		t.Fatalf("PrepareGroupUpdate valid ai group failed: %v", err)
	}
	if _, err := sysconfigservice.PrepareGroupUpdate(ctx, sysSvc, nil, "zh-CN", sysconfigcontract.GroupAI, map[string]any{
		sysconfigcontract.KeyAIDefaultHomeTab: "invalid_tab",
	}); err == nil {
		t.Fatalf("expected invalid default_home_tab to be rejected")
	}

	// H02/H03: 两个管理员偏好独立，且记住上次按 (project, site) 隔离不串记忆。
	admSvc := adminservice.NewService(db)
	pw := "$2a$10$nVJqJvlNvbZqF26X/un.huZEhsw8.Dyv0GvH/9XfFu6DhOfQ3YDc2"
	u2 := &adminmodel.AdminEntity{Username: "homepref_u2", Password: pw, Status: 1, IsAdmin: 0}
	if err := db.Create(u2).Error; err != nil {
		t.Fatal(err)
	}
	if err := admSvc.SaveHomeTabPref(ctx, 1, "ai", "proj-a", "site-a1", "ai"); err != nil {
		t.Fatalf("save u1 pref failed: %v", err)
	}
	if err := admSvc.SaveHomeTabPref(ctx, u2.ID, "last", "proj-a", "site-a1", "overview"); err != nil {
		t.Fatalf("save u2 pref failed: %v", err)
	}
	if err := admSvc.SaveHomeTabPref(ctx, u2.ID, "", "proj-a", "site-a2", "ai"); err != nil {
		t.Fatalf("save u2 site-a2 last tab failed: %v", err)
	}
	p1, err := admSvc.GetHomeTabPref(ctx, 1)
	if err != nil || p1.Pref != "ai" || p1.LastByScope["proj-a:site-a1"] != "ai" {
		t.Fatalf("unexpected p1: %+v err=%v", p1, err)
	}
	p2, err := admSvc.GetHomeTabPref(ctx, u2.ID)
	if err != nil || p2.Pref != "last" || p2.LastByScope["proj-a:site-a1"] != "overview" || p2.LastByScope["proj-a:site-a2"] != "ai" {
		t.Fatalf("unexpected p2 (cross-site or cross-account leak?): %+v err=%v", p2, err)
	}

	// H05: 首页模板已移除旧 .dash-ai 大问答卡，并含双标签与 /btw 旁问入口。
	raw, err := os.ReadFile("../../../../internal/templates/admin/dashboard.html")
	if err != nil {
		t.Fatalf("read dashboard.html: %v", err)
	}
	html := string(raw)
	if strings.Contains(html, `class="dash-ai"`) {
		t.Fatalf("dashboard.html must not keep legacy .dash-ai big QA card")
	}
	for _, needle := range []string{`data-home-tabs`, `data-home-tab="overview"`, `data-home-tab="ai"`, `data-wb-btw-input`} {
		if !strings.Contains(html, needle) {
			t.Fatalf("dashboard.html missing %s", needle)
		}
	}
	_ = http.StatusOK
}
