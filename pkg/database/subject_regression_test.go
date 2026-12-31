package database

import (
	"context"
	"errors"
	"testing"

	"go_wp/pkg/database/txctx"
	"go_wp/pkg/task"
	"gorm.io/gorm"
)

func TestWithTxNestedFailureReturnsZero(t *testing.T) {
	db := newFakeTxDB(t)
	ctx := WithTxCtx(context.Background(), db, "")
	failure := errors.New("嵌套失败")
	got, err := WithTx(ctx, db, func(*gorm.DB) (int, error) { return 42, failure })
	if got != 0 || !errors.Is(err, failure) {
		t.Fatalf("结果=%d 错误=%v", got, err)
	}
}

func TestWithTxNewDBDerivedPreservesScopeAndHooks(t *testing.T) {
	db := newFakeTxDB(t)
	hookCtx, hook, _ := task.EnterTxScope(context.Background())
	ctx := WithTxCtx(hookCtx, db, "")
	if !txctx.BindSubject(ctx, "S", 7) {
		t.Fatal("绑定主体失败")
	}
	derived := db.WithContext(context.Background()).Session(&gorm.Session{NewDB: true}).Model(&txCtxModel{})
	count := 0
	_, err := WithTx(context.Background(), derived, func(inner *gorm.DB) (int, error) {
		subject, actor, _, ok := ActiveSubject(inner.Statement.Context)
		if !ok || subject != "S" || actor != 7 {
			t.Fatalf("派生句柄丢主体: %s %d %v", subject, actor, ok)
		}
		if !task.AfterCommit(inner.Statement.Context, func() { count++ }) {
			t.Fatal("提交回调登记失败")
		}
		return 1, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || hook.Pending() != 1 {
		t.Fatalf("内层提前触发回调: count=%d pending=%d", count, hook.Pending())
	}
	if err := EnsureActiveTx(ctx); err != nil {
		t.Fatalf("内层关闭外层: %v", err)
	}
	hook.RunCommitted(nil)
	hook.RunCommitted(nil)
	if count != 1 {
		t.Fatalf("最外层回调次数=%d", count)
	}
	txctx.Close(ctx)
	called := false
	got, err := WithTx(context.Background(), derived, func(*gorm.DB) (int, error) { called = true; return 42, nil })
	if called || got != 0 || !errors.Is(err, txctx.ErrTxClosed) {
		t.Fatalf("闭槽执行=%v 结果=%d 错误=%v", called, got, err)
	}
	if !InTx(txctx.Context(context.Background(), derived)) {
		t.Fatal("闭槽丢失事务事实")
	}
}

func TestWithTxPreparedNewDBDerivedRejectsClosedScope(t *testing.T) {
	db := newFakeTxDB(t)
	ctx := WithTxCtx(context.Background(), db, "")
	derived := db.WithContext(context.Background()).Session(&gorm.Session{PrepareStmt: true, NewDB: true}).Model(&txCtxModel{})
	txctx.Close(ctx)
	called := false
	got, err := WithTx(context.Background(), derived, func(*gorm.DB) (int, error) { called = true; return 42, nil })
	if called || got != 0 || !errors.Is(err, txctx.ErrTxClosed) {
		t.Fatalf("预编译派生闭槽执行=%v 结果=%d 错误=%v", called, got, err)
	}
}
