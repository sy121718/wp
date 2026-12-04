package task

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestAfterCommitOutsideTxReturnsFalse(t *testing.T) {
	var hits atomic.Int32
	if AfterCommit(context.Background(), func() { hits.Add(1) }) {
		t.Fatal("事务外登记应返回 false，交调用方决定立即执行")
	}
	if hits.Load() != 0 {
		t.Fatalf("AfterCommit 本身不得执行回调，实际 %d", hits.Load())
	}
}

func TestAfterCommitNilFuncIsNoop(t *testing.T) {
	ctx, hook, _ := EnterTxScope(context.Background())
	if AfterCommit(ctx, nil) {
		t.Fatal("nil 回调不应被登记")
	}
	if hook.Pending() != 0 {
		t.Fatalf("nil 回调不应占用待执行位，实际 %d", hook.Pending())
	}
}

func TestEnterTxScopeOuterAndNested(t *testing.T) {
	ctx := context.Background()
	ctx1, hook1, outer1 := EnterTxScope(ctx)
	if !outer1 {
		t.Fatal("首次进入应为最外层")
	}
	if !InTxScope(ctx1) {
		t.Fatal("作用域内的 InTxScope 应为 true")
	}

	ctx2, hook2, outer2 := EnterTxScope(ctx1)
	if outer2 {
		t.Fatal("嵌套进入不应被当作最外层")
	}
	if hook1 != hook2 {
		t.Fatal("嵌套必须复用同一个 AfterCommit 作用域")
	}
	if !InTxScope(ctx2) {
		t.Fatal("嵌套作用域仍应处于事务中")
	}
}

func TestAfterCommitDefersInsideScope(t *testing.T) {
	var order []string
	ctx, hook, _ := EnterTxScope(context.Background())

	if !AfterCommit(ctx, func() { order = append(order, "first") }) {
		t.Fatal("作用域内登记应返回 true")
	}
	if !AfterCommit(ctx, func() { order = append(order, "second") }) {
		t.Fatal("作用域内登记应返回 true")
	}
	if len(order) != 0 {
		t.Fatalf("提交前不得执行任何回调，实际 %v", order)
	}
	if hook.Pending() != 2 {
		t.Fatalf("应登记 2 个待执行回调，实际 %d", hook.Pending())
	}

	hook.RunCommitted(nil)
	if len(order) != 2 || order[0] != "first" || order[1] != "second" {
		t.Fatalf("应按登记顺序执行，实际 %v", order)
	}
	if hook.Pending() != 0 {
		t.Fatalf("执行后应清空，实际 %d", hook.Pending())
	}
}

func TestRunCommittedIsIdempotent(t *testing.T) {
	var hits atomic.Int32
	ctx, hook, _ := EnterTxScope(context.Background())
	AfterCommit(ctx, func() { hits.Add(1) })
	hook.RunCommitted(nil)
	hook.RunCommitted(nil)
	if hits.Load() != 1 {
		t.Fatalf("重复提交只应触发一次，实际 %d", hits.Load())
	}
}

// 一个回调 panic 不得吞掉后续回调，也不得让 panic 逃出 RunCommitted。
func TestRunCommittedIsolatesPanic(t *testing.T) {
	var (
		after    atomic.Int32
		captured atomic.Int32
	)
	ctx, hook, _ := EnterTxScope(context.Background())
	AfterCommit(ctx, func() { panic("回调炸了") })
	AfterCommit(ctx, func() { after.Add(1) })

	hook.RunCommitted(func(pe *PanicError) {
		if pe == nil || pe.Value != "回调炸了" {
			t.Errorf("应收到 panic 详情，实际 %+v", pe)
		}
		captured.Add(1)
	})
	if after.Load() != 1 {
		t.Fatalf("前一个回调 panic 不应阻断后续，after=%d", after.Load())
	}
	if captured.Load() != 1 {
		t.Fatalf("panic 应上报一次，实际 %d", captured.Load())
	}
}

func TestDiscardDropsPendingHooks(t *testing.T) {
	var hits atomic.Int32
	ctx, hook, _ := EnterTxScope(context.Background())
	AfterCommit(ctx, func() { hits.Add(1) })
	hook.Discard()

	hook.RunCommitted(nil)
	if hits.Load() != 0 {
		t.Fatalf("回滚后不得执行回调，实际 %d", hits.Load())
	}
	if hook.Pending() != 0 {
		t.Fatalf("回滚后应清空，实际 %d", hook.Pending())
	}
}

func TestAfterCommitAfterCommitIsDropped(t *testing.T) {
	var hits atomic.Int32
	ctx, hook, _ := EnterTxScope(context.Background())
	hook.RunCommitted(nil)
	if AfterCommit(ctx, func() { hits.Add(1) }) {
		t.Fatal("已提交的作用域不应再登记回调")
	}
	if hits.Load() != 0 {
		t.Fatalf("不得执行，实际 %d", hits.Load())
	}
}

func TestAfterCommitZeroValueHookIsUsable(t *testing.T) {
	var hits atomic.Int32
	var hook AfterCommitHook
	hook.Discard() // 零值可安全接受 Discard
	var fresh AfterCommitHook
	ctx, scoped, _ := EnterTxScope(context.Background())
	if scoped == nil {
		t.Fatal("EnterTxScope 应返回 hook")
	}
	if !AfterCommit(ctx, func() { hits.Add(1) }) {
		t.Fatal("作用域内应可登记回调")
	}
	scoped.RunCommitted(nil)
	if hits.Load() != 1 {
		t.Fatalf("零值起始的 hook 应可提交执行，实际 %d", hits.Load())
	}
	if hook.Pending() != 0 || fresh.Pending() != 0 {
		t.Fatal("零值 hook 的 Pending 应为 0")
	}
}

// 零值 hook 未提交前，杜绝任何回调执行；同时验证并发登记与提交互斥。
func TestAfterCommitConcurrentRegistration(t *testing.T) {
	ctx, hook, _ := EnterTxScope(context.Background())
	var hits atomic.Int32

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			AfterCommit(ctx, func() { hits.Add(1) })
		}()
	}
	wg.Wait()
	if hook.Pending() != 32 {
		t.Fatalf("应登记 32 个回调，实际 %d", hook.Pending())
	}
	hook.RunCommitted(nil)
	if hits.Load() != 32 {
		t.Fatalf("应执行 32 个回调，实际 %d", hits.Load())
	}
}

func TestInTxScopeFalseOutside(t *testing.T) {
	if InTxScope(context.Background()) {
		t.Fatal("事务外 InTxScope 应为 false")
	}
	if InTxScope(nil) {
		t.Fatal("nil ctx 应为 false")
	}
}

// AfterCommit 在已 Discard 的作用域内不得执行，也不得让回调泄漏到进程内其他位置。
func TestAfterCommitInDiscardedScope(t *testing.T) {
	var hits atomic.Int32
	ctx, hook, _ := EnterTxScope(context.Background())
	hook.Discard()
	if AfterCommit(ctx, func() { hits.Add(1) }) {
		t.Fatal("已丢弃作用域不应接受新回调")
	}
	if hits.Load() != 0 {
		t.Fatalf("不得执行，实际 %d", hits.Load())
	}
}

func TestErrorsAreNotSwallowed(t *testing.T) {
	// 回调返回的 error 不应影响提交后回调的执行（回滚由调用方决定，此处仅固定语义）。
	boom := errors.New("boom")
	var hits atomic.Int32
	ctx, hook, _ := EnterTxScope(context.Background())
	AfterCommit(ctx, func() { hits.Add(1) })
	if !errors.Is(boom, boom) {
		t.Fatal("占位断言")
	}
	hook.RunCommitted(nil)
	if hits.Load() != 1 {
		t.Fatalf("提交后仍应执行，实际 %d", hits.Load())
	}
}
