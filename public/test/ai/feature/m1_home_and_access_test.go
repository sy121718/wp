package feature

import (
	"context"
	"strings"
	"testing"

	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	workbenchdto "go_wp/internal/module/workbench/dto"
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

	// H05 检查实际输出，首页标签由具名块根据权限和当前页生成。
	for _, tc := range []struct {
		allowed bool
		active  string
		want    string
	}{{true, "ai", "ai"}, {true, "overview", "overview"}, {false, "ai", "overview"}} {
		data := pageBaseData("首页")
		data["CanUseAI"] = tc.allowed
		data["ActiveHomeTab"] = tc.active
		data["Overview"] = workbenchdto.OverviewSnapshot{}
		data["canAccess"] = func(string, ...string) bool { return tc.allowed }
		body := renderAITemplate(t, "admin/dashboard", data)
		if strings.Contains(body, `class="dash-ai"`) || !strings.Contains(body, `data-home-tabs`) || !strings.Contains(body, `data-home-tab="overview"`) || !strings.Contains(body, `data-active-tab="`+tc.want+`"`) {
			t.Fatalf("首页标签或默认展示异常 %+v", tc)
		}
		for _, marker := range []string{`data-home-tab="ai"`, `data-home-panel="ai"`, `data-wb-btw-input`} {
			if strings.Contains(body, marker) != tc.allowed {
				t.Errorf("首页权限与实际可见入口不符 %+v %s", tc, marker)
			}
		}
	}
}
