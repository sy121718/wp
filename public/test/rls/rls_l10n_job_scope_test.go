package rlstest

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

const l10nJobInsert = "INSERT INTO sys_l10n_job (id, project_id, entity_type, entity_id, slot_path, lang, field_kind, source_hash, mode, status, attempt) " +
	"VALUES (?, ?, 'page', 'e1', 'n1.title', 'en-US', 'plain', ?, 'manual', 'pending', 0)"

// 作业表与设置表必须和槽位表一样受 project_isolation 约束。
func TestRLS_L10nJobProjectIsolation(t *testing.T) {
	db, _ := rlsFixture(t)
	pA, pB := uuid.NewString(), uuid.NewString()
	seedProject(t, db, pA, "l10n-job-A")
	seedProject(t, db, pB, "l10n-job-B")
	ctx := context.Background()
	hash := strings.Repeat("a", 64)

	if err := rls.InProjectScope(ctx, db, pA, func(tx *gorm.DB) error {
		return tx.Exec(l10nJobInsert, uuid.NewString(), pA, hash).Error
	}); err != nil {
		t.Fatalf("工程 A 内入队失败: %v", err)
	}
	if err := rls.InProjectScope(ctx, db, pA, func(tx *gorm.DB) error {
		return tx.Exec("INSERT INTO sys_l10n_setting (project_id, auto_translate, max_concurrency, batch_limit, version) VALUES (?, true, 2, 20, 1)", pA).Error
	}); err != nil {
		t.Fatalf("工程 A 内保存设置失败: %v", err)
	}

	if err := rls.InProjectScope(ctx, db, pB, func(tx *gorm.DB) error {
		var jobs, settings int64
		if err := tx.Table("sys_l10n_job").Count(&jobs).Error; err != nil {
			return err
		}
		if err := tx.Table("sys_l10n_setting").Count(&settings).Error; err != nil {
			return err
		}
		if jobs != 0 || settings != 0 {
			t.Fatalf("工程 B 不应看到工程 A 的作业/设置，实际 job=%d setting=%d", jobs, settings)
		}
		return nil
	}); err != nil {
		t.Fatalf("工程 B 读取失败: %v", err)
	}

	err := rls.InProjectScope(ctx, db, pA, func(tx *gorm.DB) error {
		return tx.Exec(l10nJobInsert, uuid.NewString(), pB, hash).Error
	})
	if err == nil {
		t.Fatal("在工程 A 作用域写工程 B 的作业应被 WITH CHECK 拒绝")
	}
}

// 同一槽位同一源文只允许一条活动作业（幂等去重的库级保证）。
func TestRLS_L10nJobActiveUnique(t *testing.T) {
	db, _ := rlsFixture(t)
	projectID := uuid.NewString()
	seedProject(t, db, projectID, "l10n-job-unique")
	ctx := context.Background()
	hash := strings.Repeat("b", 64)

	err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		if err := tx.Exec(l10nJobInsert, uuid.NewString(), projectID, hash).Error; err != nil {
			return err
		}
		return tx.Exec(l10nJobInsert, uuid.NewString(), projectID, hash).Error
	})
	if err == nil {
		t.Fatal("重复的活动作业应被部分唯一索引拒绝")
	}
}
