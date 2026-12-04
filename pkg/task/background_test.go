package task

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type ctxKey string

const testCtxKey ctxKey = "trace"

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("等待条件超时")
}

// 非事务：立即异步执行，且剥离父 ctx 的取消信号、保留 ctx.Value。
func TestRunnerGoOutsideTxRunsImmediately(t *testing.T) {
	var (
		hits    atomic.Int32
		gotVal  atomic.Value
		gotDone atomic.Bool
	)
	r := NewRunner(RunnerOptions{DefaultTimeout: 2 * time.Second, OnError: func(err error) { t.Errorf("不应有错误: %v", err) }})

	parent, cancel := context.WithCancel(context.WithValue(context.Background(), testCtxKey, "trace-1"))
	cancel() // 父 ctx 已取消：任务仍须执行

	r.Go(parent, func(ctx context.Context) error {
		if v, ok := ctx.Value(testCtxKey).(string); ok {
			gotVal.Store(v)
		}
		gotDone.Store(ctx.Done() == nil || func() bool {
			select {
			case <-ctx.Done():
				return false
			default:
				return true
			}
		}())
		hits.Add(1)
		return nil
	})

	waitFor(t, func() bool { return hits.Load() == 1 })
	if gotVal.Load() != "trace-1" {
		t.Fatalf("应继承父 ctx 的值，实际 %v", gotVal.Load())
	}
	if !gotDone.Load() {
		t.Fatal("应通过 context.WithoutCancel 剥离父取消信号")
	}
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}
}

// 事务内：RunCommitted 之前绝不执行，提交后执行。
func TestRunnerGoInsideTxWaitsForCommit(t *testing.T) {
	var hits atomic.Int32
	r := NewRunner(RunnerOptions{OnError: func(err error) { t.Errorf("不应有错误: %v", err) }})

	ctx, hook, isOuter := EnterTxScope(context.Background())
	if !isOuter {
		t.Fatal("应为最外层作用域")
	}
	r.Go(ctx, func(context.Context) error {
		hits.Add(1)
		return nil
	})
	if hits.Load() != 0 {
		t.Fatal("提交前不得执行")
	}
	if hook.Pending() != 1 {
		t.Fatalf("应挂起 1 个任务，实际 %d", hook.Pending())
	}

	hook.RunCommitted(nil)
	waitFor(t, func() bool { return hits.Load() == 1 })
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}
}

// 回滚：Discard 后任务彻底丢弃，永不执行。
func TestRunnerGoInsideTxDiscardedNeverRuns(t *testing.T) {
	var hits atomic.Int32
	r := NewRunner(RunnerOptions{OnError: func(err error) { t.Errorf("不应有错误: %v", err) }})

	ctx, hook, _ := EnterTxScope(context.Background())
	r.Go(ctx, func(context.Context) error {
		hits.Add(1)
		return nil
	})
	hook.Discard()

	// 即便随后误调 RunCommitted 也不得执行。
	hook.RunCommitted(nil)
	time.Sleep(50 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("回滚后不得执行，实际 %d", hits.Load())
	}
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}
}

// 嵌套 EnterTxScope 只在最外层提交时触发一次。
func TestRunnerGoNestedScopeFiresOnceOnOuterCommit(t *testing.T) {
	var hits atomic.Int32
	r := NewRunner(RunnerOptions{OnError: func(err error) { t.Errorf("不应有错误: %v", err) }})

	outerCtx, outerHook, outerIsOuter := EnterTxScope(context.Background())
	if !outerIsOuter {
		t.Fatal("第一层应为最外层")
	}
	r.Go(outerCtx, func(context.Context) error {
		hits.Add(1)
		return nil
	})

	innerCtx, innerHook, innerIsOuter := EnterTxScope(outerCtx)
	if innerIsOuter {
		t.Fatal("第二层不应是最外层")
	}
	if innerHook != outerHook {
		t.Fatal("嵌套应复用同一个 hook")
	}
	r.Go(innerCtx, func(context.Context) error {
		hits.Add(2)
		return nil
	})

	// 内层「提交」：复用同一个 hook，此时触发的是最外层 hook —— 因此只在最外层调用一次。
	if hits.Load() != 0 {
		t.Fatal("提交前不得执行")
	}
	outerHook.RunCommitted(nil)
	waitFor(t, func() bool { return hits.Load() == 3 })

	innerHook.RunCommitted(nil) // 幂等，不重复触发
	if hits.Load() != 3 {
		t.Fatalf("嵌套提交不应重复触发，实际 %d", hits.Load())
	}
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}
}

// Wait 阻塞至全部在途任务完成。
func TestRunnerWaitDrainsInflight(t *testing.T) {
	var done atomic.Int32
	r := NewRunner(RunnerOptions{DefaultTimeout: 2 * time.Second})

	for i := 0; i < 8; i++ {
		r.Go(context.Background(), func(ctx context.Context) error {
			time.Sleep(10 * time.Millisecond)
			done.Add(1)
			return nil
		})
	}
	if r.InFlight() == 0 {
		t.Fatal("Wait 之前应存在在途任务")
	}
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("Wait 不应报错: %v", err)
	}
	if done.Load() != 8 {
		t.Fatalf("Wait 返回时应全部完成，实际 %d/8", done.Load())
	}
	if r.InFlight() != 0 {
		t.Fatalf("Wait 返回后在途任务应为 0，实际 %d", r.InFlight())
	}
}

// Wait 超时返回 context.DeadlineExceeded。
func TestRunnerWaitTimeoutReturnsDeadlineExceeded(t *testing.T) {
	release := make(chan struct{})
	r := NewRunner(RunnerOptions{DefaultTimeout: 5 * time.Second})
	r.Go(context.Background(), func(context.Context) error {
		<-release
		return nil
	})
	waitFor(t, func() bool { return r.InFlight() == 1 })

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	err := r.Wait(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("应返回 DeadlineExceeded，实际 %v", err)
	}
	close(release)
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("释放后应能排空: %v", err)
	}
}

// 关闭后新投递上报 ErrRunnerClosing。
func TestRunnerClosingRejectsNewTasks(t *testing.T) {
	var (
		mu   sync.Mutex
		errs []error
	)
	r := NewRunner(RunnerOptions{OnError: func(err error) {
		mu.Lock()
		errs = append(errs, err)
		mu.Unlock()
	}})
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("空 Runner 排空应立刻返回: %v", err)
	}
	r.Go(context.Background(), func(context.Context) error { return nil })

	mu.Lock()
	defer mu.Unlock()
	if len(errs) != 1 || !errors.Is(errs[0], ErrRunnerClosing) {
		t.Fatalf("关闭后投递应上报 ErrRunnerClosing，实际 %v", errs)
	}
}

// 任务 error 与 panic 统一交 OnError，不炸进程。
func TestRunnerReportsErrorAndPanic(t *testing.T) {
	var (
		mu   sync.Mutex
		errs []error
	)
	r := NewRunner(RunnerOptions{OnError: func(err error) {
		mu.Lock()
		errs = append(errs, err)
		mu.Unlock()
	}})

	boom := errors.New("任务失败")
	r.Go(context.Background(), func(context.Context) error { return boom })
	r.Go(context.Background(), func(context.Context) error { panic("任务炸了") })

	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(errs) == 2
	})
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	var sawErr, sawPanic bool
	for _, e := range errs {
		if errors.Is(e, boom) {
			sawErr = true
		}
		var pe *PanicError
		if errors.As(e, &pe) {
			sawPanic = true
		}
	}
	if !sawErr || !sawPanic {
		t.Fatalf("应同时收到任务 error 与 *PanicError，实际 %v", errs)
	}
}

// DefaultTimeout 生效：超时后任务 ctx 被取消。
func TestRunnerAppliesDefaultTimeout(t *testing.T) {
	timedOut := make(chan error, 1)
	r := NewRunner(RunnerOptions{DefaultTimeout: 30 * time.Millisecond})
	r.Go(context.Background(), func(ctx context.Context) error {
		<-ctx.Done()
		timedOut <- ctx.Err()
		return ctx.Err()
	})
	select {
	case err := <-timedOut:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("应因 DefaultTimeout 超时，实际 %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("DefaultTimeout 未生效")
	}
	_ = r.Wait(context.Background())
}

// MaxConcurrent 限制同时执行数，但 Wait 仍等到全部完成。
func TestRunnerMaxConcurrent(t *testing.T) {
	var (
		current atomic.Int64
		peak    atomic.Int64
		done    atomic.Int64
	)
	r := NewRunner(RunnerOptions{DefaultTimeout: 3 * time.Second, MaxConcurrent: 2})
	for i := 0; i < 12; i++ {
		r.Go(context.Background(), func(context.Context) error {
			now := current.Add(1)
			for {
				old := peak.Load()
				if now <= old || peak.CompareAndSwap(old, now) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			current.Add(-1)
			done.Add(1)
			return nil
		})
	}
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}
	if peak.Load() > 2 {
		t.Fatalf("并发峰值 %d 超过 MaxConcurrent=2", peak.Load())
	}
	if done.Load() != 12 {
		t.Fatalf("12 个任务都应完成，实际 %d", done.Load())
	}
}

// 64 goroutine 并发投递 + 停机排空（-race 下验证无数据竞争、无丢失、无泄漏）。
func TestRunnerConcurrentDispatchAndDrain(t *testing.T) {
	const (
		workers = 64
		perW    = 4
	)
	var finished atomic.Int64
	r := NewRunner(RunnerOptions{
		DefaultTimeout: 5 * time.Second,
		MaxConcurrent:  8,
		OnError:        func(err error) { t.Errorf("不应有错误: %v", err) },
	})

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perW; j++ {
				r.Go(context.Background(), func(context.Context) error {
					finished.Add(1)
					return nil
				})
			}
		}()
	}
	wg.Wait()

	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}
	if got := finished.Load(); got != workers*perW {
		t.Fatalf("应有 %d 个任务完成，实际 %d", workers*perW, got)
	}
	if r.InFlight() != 0 {
		t.Fatalf("排空后在途数应为 0，实际 %d", r.InFlight())
	}
}

// 事务内 64 路投递 + 一次提交：全部只在提交后执行。
func TestRunnerTxScopeConcurrentDispatch(t *testing.T) {
	const workers = 64
	var after atomic.Int64
	r := NewRunner(RunnerOptions{DefaultTimeout: 5 * time.Second, MaxConcurrent: 4})
	ctx, hook, isOuter := EnterTxScope(context.Background())
	if !isOuter {
		t.Fatal("应为最外层")
	}

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.Go(ctx, func(context.Context) error {
				after.Add(1)
				return nil
			})
		}()
	}
	wg.Wait()
	if after.Load() != 0 {
		t.Fatalf("提交前不得执行，实际 %d", after.Load())
	}
	if hook.Pending() != workers {
		t.Fatalf("应挂起 %d 个任务，实际 %d", workers, hook.Pending())
	}

	hook.RunCommitted(nil)
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}
	if after.Load() != workers {
		t.Fatalf("提交后应全部执行，实际 %d/%d", after.Load(), workers)
	}
}

// nil 参数与 nil Runner 不应 panic。
func TestRunnerNilSafety(t *testing.T) {
	var nilRunner *Runner
	nilRunner.Go(context.Background(), func(context.Context) error { return nil })
	if err := nilRunner.Wait(context.Background()); err != nil {
		t.Fatalf("nil Runner 的 Wait 应返回 nil，实际 %v", err)
	}
	if nilRunner.InFlight() != 0 {
		t.Fatal("nil Runner 的在途数应为 0")
	}

	r := NewRunner(RunnerOptions{})
	r.Go(nil, nil) // nil fn 直接忽略
	r.Go(nil, func(context.Context) error { return nil })
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("nil ctx 应等价 Background，实际 %v", err)
	}
}

// GoCommitted 不受事务作用域影响，立即投递。
func TestRunnerGoCommittedIgnoresScope(t *testing.T) {
	var hits atomic.Int32
	r := NewRunner(RunnerOptions{DefaultTimeout: time.Second})
	ctx, hook, _ := EnterTxScope(context.Background())
	r.GoCommitted(ctx, func(context.Context) error {
		hits.Add(1)
		return nil
	})
	waitFor(t, func() bool { return hits.Load() == 1 })
	if hook.Pending() != 0 {
		t.Fatalf("GoCommitted 不应挂起，实际 %d", hook.Pending())
	}
	if err := r.Wait(context.Background()); err != nil {
		t.Fatalf("排空不应报错: %v", err)
	}
}
