package txctx

import (
	"context"
	"database/sql"
	"testing"

	"gorm.io/gorm"
)

func TestSubjectSlotBindingsAndDerivedHandles(t *testing.T) {
	pool := &sql.Tx{}
	tx := &gorm.DB{Statement: &gorm.Statement{ConnPool: pool}}
	ctx := With(context.Background(), tx, "P")
	if BindSite(ctx, "A") || BindSubject(ctx, "", 1) || BindSubject(ctx, "S", 0) {
		t.Fatal("未绑定主体或空参数应拒绝")
	}
	if !BindSubject(ctx, "S", 1) || !BindSubject(ctx, "S", 1) || BindSubject(ctx, "T", 1) || BindSubject(ctx, "S", 2) {
		t.Fatal("主体和操作人必须一次绑定")
	}
	if !BindSite(ctx, "A") || !BindSite(ctx, "A") || BindSite(ctx, "B") {
		t.Fatal("站点必须一次绑定")
	}
	derived := &gorm.DB{Statement: &gorm.Statement{ConnPool: pool}}
	derivedCtx := With(ctx, derived, "Q")
	if _, project, _ := Active(derivedCtx); project != "P" {
		t.Fatalf("工程被覆盖: %s", project)
	}
	subject, actor, site, ok := ActiveSubject(derivedCtx)
	if !ok || subject != "S" || actor != 1 || site != "A" {
		t.Fatalf("派生句柄丢失槽: %s %d %s %v", subject, actor, site, ok)
	}
	recovered := Context(context.Background(), derived)
	if BindSubject(recovered, "T", 1) || BindSite(recovered, "B") {
		t.Fatal("旧ctx恢复后不得换scope")
	}
	different := &gorm.DB{Statement: &gorm.Statement{ConnPool: &sql.Tx{}}}
	value, _ := derived.Statement.Settings.Load(stateSetting)
	different.Statement.Settings.Store(stateSetting, value)
	if InTx(Context(context.Background(), different)) {
		t.Fatal("不同连接不得恢复旧槽")
	}
	separate := With(ctx, different, "Q")
	if _, _, _, ok := ActiveSubject(separate); ok {
		t.Fatal("不同连接不得继承主体槽")
	}
	if !BindSubject(separate, "T", 2) {
		t.Fatal("新连接独立槽应可绑定")
	}
}

func TestSubjectSlotOutsideTransaction(t *testing.T) {
	for _, ctx := range []context.Context{nil, context.Background()} {
		if BindSubject(ctx, "S", 1) || BindSite(ctx, "A") {
			t.Fatal("事务外不得绑定")
		}
		if _, _, _, ok := ActiveSubject(ctx); ok {
			t.Fatal("事务外不得存在主体")
		}
	}
}

func TestClosedSlotRemainsRecognizable(t *testing.T) {
	tx := &gorm.DB{Statement: &gorm.Statement{ConnPool: &sql.Tx{}}}
	ctx := With(context.Background(), tx, "")
	if err := EnsureActive(ctx); err != nil {
		t.Fatal(err)
	}
	Close(ctx)
	Close(ctx)
	recovered := Context(context.Background(), tx)
	if !InTx(recovered) {
		t.Fatal("关闭槽不得当作无事务")
	}
	if EnsureActive(recovered) != ErrTxClosed {
		t.Fatal("未拒绝关闭槽")
	}
	if BindSubject(recovered, "S", 1) || BindSite(recovered, "A") || BindProject(recovered, "P") {
		t.Fatal("关闭槽不得补绑定")
	}
}

func TestActorBindingBeforeSubject(t *testing.T) {
	tx := &gorm.DB{Statement: &gorm.Statement{ConnPool: &sql.Tx{}}}
	ctx := With(context.Background(), tx, "")
	if BindActor(ctx, 0) || !BindActor(ctx, 7) || !BindActor(ctx, 7) || BindActor(ctx, 8) {
		t.Fatal("独立actor一次绑定失败")
	}
	if BindSubject(ctx, "S", 8) || !BindSubject(ctx, "S", 7) || BindActor(ctx, 8) {
		t.Fatal("主体不可换actor")
	}
	Close(ctx)
	if BindActor(ctx, 7) {
		t.Fatal("闭槽不可绑定actor")
	}
}

func TestRecoveredContextPreservesCallerValuesAndCancellation(t *testing.T) {
	type key string
	tx := &gorm.DB{Statement: &gorm.Statement{ConnPool: &sql.Tx{}}}
	original := With(context.WithValue(context.Background(), key("same"), "transaction"), tx, "")
	caller, cancel := context.WithCancel(context.WithValue(context.Background(), key("same"), "caller"))
	recovered := Context(caller, tx)
	if recovered.Value(key("same")) != "caller" {
		t.Fatal("调用方值被覆盖")
	}
	if !InTx(recovered) {
		t.Fatal("事务事实未恢复")
	}
	cancel()
	if recovered.Err() != context.Canceled {
		t.Fatalf("取消未传播: %v", recovered.Err())
	}
	select {
	case <-recovered.Done():
	default:
		t.Fatal("Done未传播")
	}
	if original.Err() != nil {
		t.Fatal("调用方取消污染原上下文")
	}
}
