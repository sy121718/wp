package rlstest

import (
	"context"
	"testing"

	"github.com/google/uuid"

	fxmodel "go_wp/internal/module/fx/model"
)

func TestRLS_FXSettingAuditIsolationNonSuperuser(t *testing.T) {
	db, _ := rlsFixture(t)
	ctx := context.Background()

	pA, pB := uuid.NewString(), uuid.NewString()
	seedProject(t, db, pA, "FX工程A")
	seedProject(t, db, pB, "FX工程B")

	// 插入两条分属工程 A / B 的审计记录（需临时在对应工程作用域写入以符合 WITH CHECK）。
	m := fxmodel.NewModel(db)
	rowA := &fxmodel.SettingAuditEntity{
		ID: uuid.NewString(), ProjectID: &pA, Module: "fx", SettingKey: "k_a",
		OldValue: "1", NewValue: "2", OperatorID: "1", OperatorName: "admin",
	}
	rowB := &fxmodel.SettingAuditEntity{
		ID: uuid.NewString(), ProjectID: &pB, Module: "fx", SettingKey: "k_b",
		OldValue: "3", NewValue: "4", OperatorID: "1", OperatorName: "admin",
	}
	if err := db.Exec(`SELECT set_config('app.project_id', ?, false)`, pA).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(rowA).Error; err != nil {
		t.Fatalf("插入工程 A 审计记录失败: %v", err)
	}
	if err := db.Exec(`SELECT set_config('app.project_id', ?, false)`, pB).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(rowB).Error; err != nil {
		t.Fatalf("插入工程 B 审计记录失败: %v", err)
	}
	if err := db.Exec(`SELECT set_config('app.project_id', '', false)`).Error; err != nil {
		t.Fatal(err)
	}

	gotA, err := m.ListSettingAudits(ctx, pA, "fx", "", 10)
	if err != nil {
		t.Fatalf("非超管查询工程 A 审计失败: %v", err)
	}
	if len(gotA) != 1 || gotA[0].SettingKey != "k_a" {
		t.Fatalf("非超管应只读到工程 A 的 1 条审计记录，实际 %+v", gotA)
	}
	gotB, err := m.ListSettingAudits(ctx, pB, "fx", "", 10)
	if err != nil {
		t.Fatalf("非超管查询工程 B 审计失败: %v", err)
	}
	if len(gotB) != 1 || gotB[0].SettingKey != "k_b" {
		t.Fatalf("非超管应只读到工程 B 的 1 条审计记录，实际 %+v", gotB)
	}
}
