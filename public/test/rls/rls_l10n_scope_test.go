package rlstest

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
)

func TestRLS_LocalizationProjectIsolation(t *testing.T) {
	db, _ := rlsFixture(t)
	pA, pB := uuid.NewString(), uuid.NewString()
	seedProject(t, db, pA, "l10n-A")
	seedProject(t, db, pB, "l10n-B")
	store := l10n.NewStore(db)
	ctx := context.Background()
	slot := l10n.Slot{EntityType: "page", EntityID: "e1", SlotPath: "n1.title", Lang: "en-US", FieldKind: l10n.KindPlain}

	if _, err := rls.InProjectScopeTx(ctx, db, pA, func(tx *gorm.DB) (l10n.Row, error) {
		return store.InsertApprovedTx(ctx, tx, pA, slot, l10n.Approved{Text: "A", SourceText: "甲", Engine: l10n.EngineManual})
	}); err != nil {
		t.Fatalf("工程 A 内写入失败: %v", err)
	}

	rowsB, err := rls.InProjectScopeTx(ctx, db, pB, func(tx *gorm.DB) ([]l10n.Row, error) {
		return store.ListTx(ctx, tx, pB, l10n.Query{EntityType: "page"})
	})
	if err != nil {
		t.Fatalf("工程 B 内读取失败: %v", err)
	}
	if len(rowsB) != 0 {
		t.Fatalf("工程 B 不应看到工程 A 的译文，实际 %d 行", len(rowsB))
	}

	err = rls.InProjectScope(ctx, db, pA, func(tx *gorm.DB) error {
		_, ierr := store.InsertApprovedTx(ctx, tx, pB, slot, l10n.Approved{
			Text: "B", SourceText: "乙", Engine: l10n.EngineManual,
		})
		return ierr
	})
	if err == nil {
		t.Fatal("在工程 A 作用域写工程 B 的行应被 RLS WITH CHECK 拒绝")
	}

	err = rls.InProjectScope(ctx, db, pB, func(tx *gorm.DB) error {
		_, gerr := store.GetTx(ctx, tx, pB, slot)
		return gerr
	})
	if !errors.Is(err, l10n.ErrNotFound) {
		t.Fatalf("工程 B 读取同名槽位应查不到，实际 %v", err)
	}
}

func TestRLS_LocalizationSqlGuards(t *testing.T) {
	db, _ := rlsFixture(t)
	projectID := uuid.NewString()
	seedProject(t, db, projectID, "l10n-guards")
	ctx := context.Background()
	hash := "repeat('a',64)"

	cases := []struct{ name, sql string }{
		{
			name: "已审侧有文本缺哈希",
			sql: "INSERT INTO sys_localization (project_id, entity_type, entity_id, slot_path, lang, field_kind, " +
				"approved_text, approved_source_text, approved_engine, approved_at, row_token, version, update_time) " +
				"VALUES (?, 'page', 'e1', 'p', 'en-US', 'plain', 'txt', 'src', 'manual', now(), gen_random_uuid(), 1, now())",
		},
		{
			name: "已审侧空文本",
			sql: "INSERT INTO sys_localization (project_id, entity_type, entity_id, slot_path, lang, field_kind, " +
				"approved_text, approved_source_hash, approved_source_text, approved_engine, approved_at, row_token, version, update_time) " +
				"VALUES (?, 'page', 'e1', 'p', 'en-US', 'plain', '', " + hash + ", 'src', 'manual', now(), gen_random_uuid(), 1, now())",
		},
		{
			name: "草稿引擎 ai 缺任务标识",
			sql: "INSERT INTO sys_localization (project_id, entity_type, entity_id, slot_path, lang, field_kind, " +
				"draft_text, draft_source_hash, draft_engine, draft_updated_at, row_token, version, update_time) " +
				"VALUES (?, 'page', 'e1', 'p', 'en-US', 'plain', 'txt', " + hash + ", 'ai', now(), gen_random_uuid(), 1, now())",
		},
		{
			name: "非 ai 草稿带任务标识",
			sql: "INSERT INTO sys_localization (project_id, entity_type, entity_id, slot_path, lang, field_kind, " +
				"draft_text, draft_source_hash, draft_engine, draft_job_id, draft_updated_at, row_token, version, update_time) " +
				"VALUES (?, 'page', 'e1', 'p', 'en-US', 'plain', 'txt', " + hash + ", 'manual', 'job', now(), gen_random_uuid(), 1, now())",
		},
		{
			name: "两侧皆空",
			sql: "INSERT INTO sys_localization (project_id, entity_type, entity_id, slot_path, lang, field_kind, " +
				"row_token, version, update_time) VALUES (?, 'page', 'e1', 'p', 'en-US', 'plain', gen_random_uuid(), 1, now())",
		},
		{
			name: "非法 field_kind",
			sql: "INSERT INTO sys_localization (project_id, entity_type, entity_id, slot_path, lang, field_kind, " +
				"approved_text, approved_source_hash, approved_source_text, approved_engine, approved_at, row_token, version, update_time) " +
				"VALUES (?, 'page', 'e1', 'p', 'en-US', 'markdown', 'txt', " + hash + ", 'src', 'manual', now(), gen_random_uuid(), 1, now())",
		},
		{
			name: "version 非正",
			sql: "INSERT INTO sys_localization (project_id, entity_type, entity_id, slot_path, lang, field_kind, " +
				"approved_text, approved_source_hash, approved_source_text, approved_engine, approved_at, row_token, version, update_time) " +
				"VALUES (?, 'page', 'e1', 'p', 'en-US', 'plain', 'txt', " + hash + ", 'src', 'manual', now(), gen_random_uuid(), 0, now())",
		},
	}

	for _, c := range cases {
		err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
			return tx.Exec(c.sql, projectID).Error
		})
		if err == nil {
			t.Fatalf("%s 应被 SQL 约束拒绝", c.name)
		}
	}
}
