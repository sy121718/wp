package task

import (
	"context"
	"sync"
)

// afterCommitCtxKey 是事务提交后回调作用域在 ctx 中的私有键。
type afterCommitCtxKey struct{}

// AfterCommitHook 承载一次最外层事务的提交后回调。
//
// 零值可直接使用，但请通过 EnterTxScope 获取，以保证同一事务作用域内所有嵌套层级
// 共享同一个 hook 实例。
type AfterCommitHook struct {
	mu     sync.Mutex
	hooks  []func()
	closed bool
}

// EnterTxScope 为最外层事务建立提交后回调作用域。
//
// 若 ctx 已处于外层事务作用域中（嵌套事务 / SavePoint），直接复用外层 hook 并返回
// isOuter=false —— 保证嵌套层级只在最外层真正 COMMIT 之后统一触发一次回调。
func EnterTxScope(ctx context.Context) (txCtx context.Context, hook *AfterCommitHook, isOuter bool) {
	ctx = normalizeCtx(ctx)
	if existing, ok := ctx.Value(afterCommitCtxKey{}).(*AfterCommitHook); ok && existing != nil {
		return ctx, existing, false
	}
	hook = &AfterCommitHook{}
	return context.WithValue(ctx, afterCommitCtxKey{}, hook), hook, true
}

// AfterCommit 在 ctx 处于事务作用域中时登记回调并返回 true（待最外层提交后按 FIFO 执行）。
//
// 返回 false 表示当前不在事务中，由调用方决定是否立即执行。
func AfterCommit(ctx context.Context, fn func()) bool {
	if fn == nil {
		return false
	}
	ctx = normalizeCtx(ctx)
	hook, ok := ctx.Value(afterCommitCtxKey{}).(*AfterCommitHook)
	if !ok || hook == nil {
		return false
	}
	return hook.append(fn)
}

// InTxScope 判断 ctx 是否处于事务提交后回调作用域中。
func InTxScope(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	_, ok := ctx.Value(afterCommitCtxKey{}).(*AfterCommitHook)
	return ok
}

// append 登记回调；作用域已结束（已提交或已丢弃）时返回 false，避免迟到回调永不执行。
func (h *AfterCommitHook) append(fn func()) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return false
	}
	h.hooks = append(h.hooks, fn)
	return true
}

// RunCommitted 按登记顺序（FIFO）依次执行所有回调并清空。
//
// 单个回调 panic 不影响后续回调：交给 onPanic 处理，onPanic 为 nil 时安全兜底忽略。
// 该方法幂等：重复调用只在首次执行回调。
func (h *AfterCommitHook) RunCommitted(onPanic func(*PanicError)) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	hooks := h.hooks
	h.hooks = nil
	h.closed = true
	h.mu.Unlock()

	for _, fn := range hooks {
		runHook(fn, onPanic)
	}
}

// Discard 事务回滚时调用，清空全部未执行回调。
func (h *AfterCommitHook) Discard() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.hooks = nil
	h.closed = true
	h.mu.Unlock()
}

// Pending 返回尚未执行的回调数量。
func (h *AfterCommitHook) Pending() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.hooks)
}

func runHook(fn func(), onPanic func(*PanicError)) {
	if fn == nil {
		return
	}
	defer func() {
		if rec := recover(); rec != nil {
			if onPanic != nil {
				onPanic(newPanicError(rec))
			}
		}
	}()
	fn()
}
