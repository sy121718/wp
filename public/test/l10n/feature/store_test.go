package feature

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func l10nSlot(entityID, path, lang string) l10n.Slot {
	return l10n.Slot{EntityType: "page", EntityID: entityID, SlotPath: path, Lang: lang, FieldKind: l10n.KindPlain}
}

func inScope[T any](t *testing.T, db *gorm.DB, projectID string, fn func(tx *gorm.DB) (T, error)) T {
	t.Helper()
	out, err := rls.InProjectScopeTx(context.Background(), db, projectID, fn)
	if err != nil {
		t.Fatalf("工程作用域事务失败: %v", err)
	}
	return out
}

func TestStoreFirstWriteIsInsertOnly(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-store")
	store := l10n.NewStore(db)
	slot := l10nSlot("page-1", "n1.title", "en-US")

	row := inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.InsertApprovedTx(context.Background(), tx, projectID, slot, l10n.Approved{
			Text: "Hello", SourceText: "你好", Engine: l10n.EngineManual,
		})
	})
	if row.Version != 1 || row.RowToken == "" {
		t.Fatalf("首次写入应得到 version=1 且生成 row_token，实际 %+v", row)
	}
	if text, stale, ok := row.Effective(*row.ApprovedSourceHash); !ok || text != "Hello" || stale {
		t.Fatalf("已审值应可直接使用，实际 %q stale=%v ok=%v", text, stale, ok)
	}

	if err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		_, ierr := store.InsertApprovedTx(context.Background(), tx, projectID, slot, l10n.Approved{
			Text: "Again", SourceText: "你好", Engine: l10n.EngineManual,
		})
		return ierr
	}); !errors.Is(err, l10n.ErrConflict) {
		t.Fatalf("重复首次写入应返回冲突，实际 %v", err)
	}
}

func inScope2(t *testing.T, db *gorm.DB, projectID string, fn func(tx *gorm.DB) error) error {
	t.Helper()
	var out error
	_ = rls.InProjectScope(context.Background(), db, projectID, func(tx *gorm.DB) error {
		out = fn(tx)
		// 业务错误要让事务回滚，否则已中止的事务在提交时会再次报错、掩盖真实原因。
		return out
	})
	return out
}

func TestStoreConditionalUpdateRejectsStaleVersion(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-store")
	store := l10n.NewStore(db)
	slot := l10nSlot("page-2", "n1.title", "en-US")

	first := inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.InsertApprovedTx(context.Background(), tx, projectID, slot, l10n.Approved{
			Text: "Hello", SourceText: "你好", Engine: l10n.EngineManual,
		})
	})

	updated := inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.WriteApprovedTx(context.Background(), tx, projectID, slot, l10n.Seq{
			RowToken: first.RowToken, Version: first.Version,
		}, l10n.Approved{Text: "Hi", SourceText: "你好", Engine: l10n.EngineManual})
	})
	if updated.Version != 2 {
		t.Fatalf("保存后版本应递增到 2，实际 %d", updated.Version)
	}

	err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		_, werr := store.WriteApprovedTx(context.Background(), tx, projectID, slot, l10n.Seq{
			RowToken: first.RowToken, Version: first.Version,
		}, l10n.Approved{Text: "Old", SourceText: "你好", Engine: l10n.EngineManual})
		return werr
	})
	if !errors.Is(err, l10n.ErrConflict) {
		t.Fatalf("过期版本写入应返回冲突，实际 %v", err)
	}
}

func TestStoreDraftNeverLeaksIntoApproved(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-store")
	store := l10n.NewStore(db)
	slot := l10nSlot("page-3", "n1.title", "en-US")
	ctx := context.Background()

	row := inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.InsertDraftTx(ctx, tx, projectID, slot, l10n.Draft{
			Text: "Drafted", SourceText: "你好", Engine: l10n.EngineAI, JobID: "job-1",
		})
	})
	if row.ApprovedText != nil {
		t.Fatalf("草稿行不得写入已审侧，实际 %+v", row.ApprovedText)
	}
	if text, _, ok := row.Effective("whatever"); ok {
		t.Fatalf("只有草稿时构建不得读到译文，实际 %q", text)
	}

	approved := inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.ApproveDraftTx(ctx, tx, projectID, slot, l10n.Seq{
			RowToken: row.RowToken, Version: row.Version, SourceHash: *row.DraftSourceHash,
		}, "你好", l10n.EngineManual, row.UpdateTime)
	})
	if approved.DraftText != nil {
		t.Fatalf("审核后草稿侧应清空，实际 %q", *approved.DraftText)
	}
	if approved.ApprovedText == nil || *approved.ApprovedText != "Drafted" {
		t.Fatalf("审核后已审侧应为草稿内容，实际 %+v", approved.ApprovedText)
	}
	if approved.Version != row.Version+1 {
		t.Fatalf("审核后版本应 +1，实际 %d", approved.Version)
	}
}

func TestStoreApproveRejectsChangedSource(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-store")
	store := l10n.NewStore(db)
	slot := l10nSlot("page-4", "n1.title", "en-US")
	ctx := context.Background()

	row := inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.InsertDraftTx(ctx, tx, projectID, slot, l10n.Draft{
			Text: "Drafted", SourceText: "你好", Engine: l10n.EngineManual,
		})
	})
	err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		_, aerr := store.ApproveDraftTx(ctx, tx, projectID, slot, l10n.Seq{
			RowToken: row.RowToken, Version: row.Version, SourceHash: *row.DraftSourceHash,
		}, "原文已改", l10n.EngineManual, row.UpdateTime)
		return aerr
	})
	if !errors.Is(err, l10n.ErrConflict) {
		t.Fatalf("原文变化后审核草稿应返回冲突，实际 %v", err)
	}
}

func TestStoreClearRemovesRowWhenBothSidesEmpty(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-store")
	store := l10n.NewStore(db)
	slot := l10nSlot("page-5", "n1.title", "en-US")

	row := inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
		return store.InsertApprovedTx(context.Background(), tx, projectID, slot, l10n.Approved{
			Text: "Hello", SourceText: "你好", Engine: l10n.EngineManual,
		})
	})
	if err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		return store.ClearTx(context.Background(), tx, projectID, slot, l10n.Seq{
			RowToken: row.RowToken, Version: row.Version,
		}, l10n.SideApproved)
	}); err != nil {
		t.Fatalf("清空唯一一侧应删除整行，实际 %v", err)
	}
	if err := inScope2(t, db, projectID, func(tx *gorm.DB) error {
		_, gerr := store.GetTx(context.Background(), tx, projectID, slot)
		return gerr
	}); !errors.Is(err, l10n.ErrNotFound) {
		t.Fatalf("清空后应查不到行，实际 %v", err)
	}
}

func TestStoreTranslationMemory(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "l10n-store")
	store := l10n.NewStore(db)

	for _, id := range []string{"t1", "t2"} {
		slot := l10nSlot(id, "n1.title", "en-US")
		inScope(t, db, projectID, func(tx *gorm.DB) (l10n.Row, error) {
			return store.InsertApprovedTx(context.Background(), tx, projectID, slot, l10n.Approved{
				Text: "Hello", SourceText: "你好", Engine: l10n.EngineManual,
			})
		})
	}
	hash, err := l10n.SourceHash("你好", l10n.KindPlain)
	if err != nil {
		t.Fatalf("计算源哈希失败: %v", err)
	}
	hits := inScope(t, db, projectID, func(tx *gorm.DB) ([]l10n.TMHit, error) {
		return store.TranslationMemoryTx(context.Background(), tx, projectID, hash, "en-US", 5)
	})
	if len(hits) != 2 {
		t.Fatalf("同源同语言应命中 2 条记忆，实际 %d", len(hits))
	}
	for _, h := range hits {
		if h.Text != "Hello" || h.SourceText != "你好" {
			t.Fatalf("记忆内容异常: %+v", h)
		}
	}
}
