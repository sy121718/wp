// Package task 提供结构化并发原语与事务提交后的轻异步排空。
//
// 本包只依赖标准库：不 import internal/**、pkg/database、pkg/rls、gin 或 gorm。
// 依赖方向是「database / rls → task」，反向引用会立刻形成 import 环。
//
// 三条使用纪律：
//  1. 事务内不得并发查库：PostgreSQL 单条 *sql.Tx 不支持多 goroutine 并发发 SQL，
//     因此 database.InTx(ctx) == true 时不要用 Run/Both/Map 并发查库。
//  2. 所有入口自带 panic 恢复，单个子任务 panic 只作为错误返回，不拖死进程，也不泄漏 goroutine。
//  3. 本包不持有任何包级全局实例：Runner 由启动层显式构造并注入。
package task

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
	"time"
)

// PanicError 把子 goroutine 的 panic 变成普通 error 交回调用方。
type PanicError struct {
	Value any
	Stack []byte
}

func (e *PanicError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("task: 子任务 panic: %v", e.Value)
}

// Unwrap 保留被 panic 的 error 的链路，便于调用方 errors.Is / errors.As。
func (e *PanicError) Unwrap() error {
	if e == nil {
		return nil
	}
	err, ok := e.Value.(error)
	if !ok {
		return nil
	}
	return err
}

func newPanicError(v any) *PanicError {
	return &PanicError{Value: v, Stack: debug.Stack()}
}

func normalizeCtx(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// invoke 在带 panic 恢复的前提下执行一个无返回值任务。
func invoke(ctx context.Context, fn func(context.Context) error) (err error) {
	if fn == nil {
		return nil
	}
	defer func() {
		if rec := recover(); rec != nil {
			err = newPanicError(rec)
		}
	}()
	return fn(ctx)
}

// call 在带 panic 恢复的前提下执行一个带返回值任务。
func call[R any](ctx context.Context, fn func(context.Context) (R, error)) (out R, err error) {
	if fn == nil {
		return out, nil
	}
	defer func() {
		if rec := recover(); rec != nil {
			var zero R
			out = zero
			err = newPanicError(rec)
		}
	}()
	return fn(ctx)
}

// Run 并发执行一组函数并等待它们全部退出。
//
//   - len(fns) == 0 直接返回 nil；len(fns) == 1 在当前 goroutine 执行（零额外 goroutine）。
//   - 多路时任一函数返回非 nil error 或 panic，立即取消派生上下文通知兄弟任务提前退出，
//     等全部 goroutine 退出后返回**首个**错误（按 sync.Once 记录，不吞错）。
func Run(ctx context.Context, fns ...func(context.Context) error) error {
	switch len(fns) {
	case 0:
		return nil
	case 1:
		return invoke(normalizeCtx(ctx), fns[0])
	}

	ctx = normalizeCtx(ctx)
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg    sync.WaitGroup
		once  sync.Once
		first error
	)
	for _, fn := range fns {
		wg.Add(1)
		go func(fn func(context.Context) error) {
			defer wg.Done()
			if err := invoke(subCtx, fn); err != nil {
				once.Do(func() { first = err })
				cancel()
			}
		}(fn)
	}
	wg.Wait()
	return first
}

// Both 并发执行两路带返回值函数；任一失败返回两个零值与错误。
func Both[A, B any](
	ctx context.Context,
	fnA func(context.Context) (A, error),
	fnB func(context.Context) (B, error),
) (A, B, error) {
	var (
		a A
		b B
	)
	err := Run(ctx,
		func(c context.Context) error {
			v, ferr := call(c, fnA)
			if ferr != nil {
				return ferr
			}
			a = v
			return nil
		},
		func(c context.Context) error {
			v, ferr := call(c, fnB)
			if ferr != nil {
				return ferr
			}
			b = v
			return nil
		},
	)
	if err != nil {
		var zeroA A
		var zeroB B
		return zeroA, zeroB, err
	}
	return a, b, nil
}

// Triple 并发执行三路带返回值函数；任一失败返回三个零值与错误。
func Triple[A, B, C any](
	ctx context.Context,
	fnA func(context.Context) (A, error),
	fnB func(context.Context) (B, error),
	fnC func(context.Context) (C, error),
) (A, B, C, error) {
	var (
		a A
		b B
		c C
	)
	err := Run(ctx,
		func(sub context.Context) error {
			v, ferr := call(sub, fnA)
			if ferr != nil {
				return ferr
			}
			a = v
			return nil
		},
		func(sub context.Context) error {
			v, ferr := call(sub, fnB)
			if ferr != nil {
				return ferr
			}
			b = v
			return nil
		},
		func(sub context.Context) error {
			v, ferr := call(sub, fnC)
			if ferr != nil {
				return ferr
			}
			c = v
			return nil
		},
	)
	if err != nil {
		var (
			zeroA A
			zeroB B
			zeroC C
		)
		return zeroA, zeroB, zeroC, err
	}
	return a, b, c, nil
}

// Map 并发处理切片，结果严格按原下标保序。
//
// limit > 0 时用容量为 limit 的信号量限制并发数；limit <= 0 不限并发。
// 任一元素失败立即取消其余任务，等全部 goroutine 退出后返回 (nil, err)。
func Map[T, R any](
	ctx context.Context,
	limit int,
	items []T,
	fn func(context.Context, T) (R, error),
) ([]R, error) {
	if len(items) == 0 {
		return []R{}, nil
	}

	ctx = normalizeCtx(ctx)
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	out := make([]R, len(items))
	var sem chan struct{}
	if limit > 0 && limit < len(items) {
		sem = make(chan struct{}, limit)
	}

	var (
		wg    sync.WaitGroup
		once  sync.Once
		first error
	)
	for i := range items {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if sem != nil {
				// 取信号量时必须同时监听取消，否则兄弟失败后这里会死等。
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-subCtx.Done():
					return
				}
			}
			if subCtx.Err() != nil {
				return
			}
			v, err := call(subCtx, func(c context.Context) (R, error) { return fn(c, items[i]) })
			if err != nil {
				once.Do(func() { first = err })
				cancel()
				return
			}
			out[i] = v
		}(i)
	}
	wg.Wait()
	if first != nil {
		return nil, first
	}
	if err := subCtx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Each 是 Map 的无返回值版本：并发遍历切片，任一失败取消其余并返回首个错误。
func Each[T any](
	ctx context.Context,
	limit int,
	items []T,
	fn func(context.Context, T) error,
) error {
	_, err := Map(ctx, limit, items, func(c context.Context, item T) (struct{}, error) {
		return struct{}{}, fn(c, item)
	})
	return err
}

// Timeout 为单个函数施加超时上限（d <= 0 直接执行）。
//
// 函数在当前 goroutine 执行、不额外起 goroutine，因此不会因为超时留下孤儿协程；
// fn 需要自己监听 ctx.Done() 才能真正提前退出。
func Timeout[R any](ctx context.Context, d time.Duration, fn func(context.Context) (R, error)) (R, error) {
	ctx = normalizeCtx(ctx)
	if d <= 0 {
		return call(ctx, fn)
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	return call(timeoutCtx, fn)
}
