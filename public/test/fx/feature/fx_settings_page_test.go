package feature

import (
	"context"
	"testing"

	fxcontract "go_wp/internal/module/fx/contract"
)

// 设置保存写审计；页面能渲染出三张卡片。
func TestFxSettingsSaveWritesAudit(t *testing.T) {
	svc, db, pid := newFXFixture(t, &stubProvider{name: "ecb", rate: "7.10"})
	ctx := context.Background()

	before, err := svc.GetSettings(ctx, pid)
	if err != nil {
		t.Fatalf("读设置失败: %v", err)
	}
	if _, serr := svc.SaveSettings(ctx, &fxcontract.SaveSettingsReq{
		ProjectID: pid, AutoSyncEnabled: true, Provider: "ecb",
		DeviationThresholdPct: 35, StaleAlertDays: 5, BlockOnStale: true,
		OperatorID: "1", OperatorName: "李四",
	}); serr != nil {
		t.Fatalf("保存设置失败: %v", serr)
	}
	after, _ := svc.GetSettings(ctx, pid)
	if after.DeviationThresholdPct != 35 || !after.BlockOnStale {
		t.Fatalf("设置未生效：%+v", after)
	}
	_ = before

	var n int
	if err := db.Raw("SELECT count(*) FROM setting_audit_logs WHERE module='fx' AND operator_name='李四'").
		Scan(&n).Error; err != nil {
		t.Fatalf("读审计失败: %v", err)
	}
	if n == 0 {
		t.Fatalf("保存设置必须写审计日志")
	}
	// 审计表追加式：UPDATE 被拒。
	if err := db.Exec("UPDATE setting_audit_logs SET new_value='x'").Error; err == nil {
		t.Fatalf("对 setting_audit_logs 执行 UPDATE 应被拒绝")
	}
}
