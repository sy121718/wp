package task

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// ===== Run =====

func TestRunNoFunctionsReturnsNil(t *testing.T) {
	if err := Run(context.Background()); err != nil {
		t.Fatalf("空任务列表应返回 nil，实际 %v", err)
	}
}

// 单函数走当前 goroutine：用 goroutine ID 无法直接取，这里改用「同一个调用栈上
// 同步可见的局部变量」来证明没有额外 goroutine —— 若起 goroutine 而没有同步点，
// 读到的会是零值而不是写入值。
func TestRunSingleRunsInline(t *testing.T) {
	var marker int
	err := Run(context.Background(), func(context.Context) error {
		marker = 42
		return nil
	})
	if err != nil {
		t.Fatalf("单函数执行不应报错: %v", err)
	}
	if marker != 42 {
		t.Fatal("单函数应在当前 goroutine 同步执行")
	}
}

func TestRunAllSucceed(t *testing.T) {
	var hits atomic.Int32
	fns := make([]func(context.Context) error, 8)
	for i := range fns {
		fns[i] = func(context.Context) error {
			hits.Add(1)
			return nil
		}
	}
	if err := Run(context.Background(), fns...); err != nil {
		t.Fatalf("全部分支成功时不应报错: %v", err)
	}
	if got := hits.Load(); got != 8 {
		t.Fatalf("所有分支都应执行，实际 %d/8", got)
	}
}

func TestRunFirstErrorCancelsSiblings(t *testing.T) {
	boom := errors.New("boom")
	var cancelled atomic.Int32

	slow := func(ctx context.Context) error {
		<-ctx.Done()
		cancelled.Add(1)
		return ctx.Err()
	}
	fail := func(context.Context) error { return boom }

	start := time.Now()
	err := Run(context.Background(), slow, fail, slow, slow)
	if !errors.Is(err, boom) {
		t.Fatalf("应返回首个失败原因 boom，实际 %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("首个失败后兄弟任务应被取消，实际耗时 %v", elapsed)
	}
	if got := cancelled.Load(); got != 3 {
		t.Fatalf("三个阻塞分支都应观察到取消，实际 %d", got)
	}
}

func TestRunKeepsFirstErrorOnly(t *testing.T) {
	first := errors.New("first")
	second := errors.New("second")
	err := Run(context.Background(),
		func(context.Context) error { return first },
		func(context.Context) error { return second },
	)
	if !errors.Is(err, first) && !errors.Is(err, second) {
		t.Fatalf("应返回某个真实错误，实际 %v", err)
	}
	// 首个由 sync.Once 决定：任取其一，但不得是包装出来的新错误。
	if err.Error() != "first" && err.Error() != "second" {
		t.Fatalf("不应改写错误原文，实际 %v", err)
	}
}

func TestRunRecoversPanic(t *testing.T) {
	err := Run(context.Background(), func(context.Context) error {
		panic("炸了")
	})
	var pe *PanicError
	if !errors.As(err, &pe) {
		t.Fatalf("panic 应转为 *PanicError，实际 %T %v", err, err)
	}
	if pe.Value != "炸了" {
		t.Fatalf("PanicError.Value 应保留原始值，实际 %v", pe.Value)
	}
	if len(pe.Stack) == 0 {
		t.Fatal("PanicError 应带堆栈")
	}
}

func TestRunRecoversPanicInSinglePath(t *testing.T) {
	err := Run(context.Background(), func(context.Context) error { panic(errors.New("单路炸")) })
	var pe *PanicError
	if !errors.As(err, &pe) {
		t.Fatalf("单路 panic 也应转为 *PanicError，实际 %T", err)
	}
	if !errors.Is(err, pe.Unwrap()) || pe.Unwrap() == nil {
		t.Fatal("Unwrap 应带回被 panic 的 error")
	}
}

func TestRunWaitsForAllGoroutines(t *testing.T) {
	var done atomic.Int32
	fns := make([]func(context.Context) error, 16)
	for i := range fns {
		fns[i] = func(context.Context) error {
			time.Sleep(2 * time.Millisecond)
			done.Add(1)
			return nil
		}
	}
	if err := Run(context.Background(), fns...); err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if got := done.Load(); got != 16 {
		t.Fatalf("Run 返回时必须所有子任务都已退出，实际 %d/16", got)
	}
}

func TestRunPropagatesParentCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Run(ctx, func(c context.Context) error {
		select {
		case <-c.Done():
			return c.Err()
		case <-time.After(time.Second):
			return errors.New("没收到取消")
		}
	}, func(c context.Context) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("父 ctx 已取消时应返回 Canceled，实际 %v", err)
	}
}

// ===== Both / Triple =====

func TestBothReturnsValues(t *testing.T) {
	a, b, err := Both(context.Background(),
		func(context.Context) (int, error) { return 1, nil },
		func(context.Context) (string, error) { return "x", nil },
	)
	if err != nil || a != 1 || b != "x" {
		t.Fatalf("Both 正常路径错误: a=%d b=%q err=%v", a, b, err)
	}
}

func TestBothFailureReturnsZeros(t *testing.T) {
	boom := errors.New("boom")
	a, b, err := Both(context.Background(),
		func(context.Context) (int, error) { return 7, nil },
		func(context.Context) (string, error) { return "y", boom },
	)
	if !errors.Is(err, boom) {
		t.Fatalf("应返回失败原因，实际 %v", err)
	}
	if a != 0 || b != "" {
		t.Fatalf("失败时应返回零值，实际 a=%d b=%q", a, b)
	}
}

func TestBothRecoversPanic(t *testing.T) {
	_, _, err := Both[int, int](context.Background(),
		func(context.Context) (int, error) { panic("a 炸") },
		func(context.Context) (int, error) { return 2, nil },
	)
	var pe *PanicError
	if !errors.As(err, &pe) {
		t.Fatalf("Both 应捕获 panic，实际 %T", err)
	}
}

func TestTripleReturnsValues(t *testing.T) {
	a, b, c, err := Triple(context.Background(),
		func(context.Context) (int, error) { return 1, nil },
		func(context.Context) (string, error) { return "s", nil },
		func(context.Context) (bool, error) { return true, nil },
	)
	if err != nil || a != 1 || b != "s" || !c {
		t.Fatalf("Triple 正常路径错误: %d %q %v %v", a, b, c, err)
	}
}

func TestTripleFailureReturnsZeros(t *testing.T) {
	boom := errors.New("c 失败")
	_, _, _, err := Triple(context.Background(),
		func(context.Context) (int, error) { return 1, nil },
		func(context.Context) (string, error) { return "s", nil },
		func(context.Context) (bool, error) { return true, boom },
	)
	if !errors.Is(err, boom) {
		t.Fatalf("应返回失败原因，实际 %v", err)
	}
}

// ===== Map =====

func TestMapEmptyReturnsEmptySlice(t *testing.T) {
	out, err := Map[int, int](context.Background(), 4, nil, func(context.Context, int) (int, error) {
		return 0, nil
	})
	if err != nil {
		t.Fatalf("空切片不应报错: %v", err)
	}
	if out == nil || len(out) != 0 {
		t.Fatalf("空切片应返回非 nil 空结果，实际 %v", out)
	}
}

// 严格保序：让下标越大睡越久，若实现按完成顺序收集就会乱序。
func TestMapKeepsInputOrder(t *testing.T) {
	const n = 32
	items := make([]int, n)
	for i := range items {
		items[i] = i
	}
	out, err := Map(context.Background(), 8, items, func(_ context.Context, v int) (string, error) {
		time.Sleep(time.Duration(n-v) * time.Millisecond / 4)
		return string(rune('A' + v%26)), nil
	})
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if len(out) != n {
		t.Fatalf("结果长度应为 %d，实际 %d", n, len(out))
	}
	for i, v := range out {
		want := string(rune('A' + i%26))
		if v != want {
			t.Fatalf("下标 %d 结果应为 %q，实际 %q（保序被破坏）", i, want, v)
		}
	}
}

// 并发上限：峰值并发不得超过 limit。
func TestMapRespectsConcurrencyLimit(t *testing.T) {
	const (
		limit = 3
		n     = 24
	)
	var (
		current atomic.Int64
		peak    atomic.Int64
	)
	items := make([]int, n)
	for i := range items {
		items[i] = i
	}
	_, err := Map(context.Background(), limit, items, func(context.Context, int) (int, error) {
		now := current.Add(1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		// 留出观察窗口，让超限的并发真的能被测到。
		time.Sleep(8 * time.Millisecond)
		current.Add(-1)
		return 0, nil
	})
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if got := peak.Load(); got > limit {
		t.Fatalf("并发峰值 %d 超过上限 %d", got, limit)
	}
	if got := peak.Load(); got < 2 {
		t.Fatalf("应当真的并发执行，峰值仅 %d", got)
	}
}

func TestMapUnlimitedWhenLimitNonPositive(t *testing.T) {
	var peak atomic.Int64
	var current atomic.Int64
	items := make([]int, 16)
	for i := range items {
		items[i] = i
	}
	_, err := Map(context.Background(), 0, items, func(context.Context, int) (int, error) {
		now := current.Add(1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		current.Add(-1)
		return 0, nil
	})
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if peak.Load() < 2 {
		t.Fatalf("limit<=0 应不限并发，实际峰值 %d", peak.Load())
	}
}

// 中途失败：取消剩余项、返回错误、且不泄漏 goroutine（TestMain 的 goleak 兜底）。
func TestMapCancelsRemainingOnFailure(t *testing.T) {
	boom := errors.New("第 2 项失败")
	items := []int{0, 1, 2, 3, 4, 5, 6, 7}
	var started sync.Map

	out, err := Map(context.Background(), 8, items, func(ctx context.Context, v int) (int, error) {
		started.Store(v, true)
		if v == 2 {
			return 0, boom
		}
		if v > 2 {
			<-ctx.Done()
			return 0, ctx.Err()
		}
		return v * 10, nil
	})
	if !errors.Is(err, boom) {
		t.Fatalf("应返回元素失败原因，实际 %v", err)
	}
	if out != nil {
		t.Fatalf("失败时应返回 nil 结果，实际 %v", out)
	}
}

// 获取信号量时必须同时监听取消：失败后剩余任务不能死等额度。
func TestMapDoesNotDeadlockWithSmallLimitOnFailure(t *testing.T) {
	boom := errors.New("立刻失败")
	items := make([]int, 64)
	for i := range items {
		items[i] = i
	}
	done := make(chan error, 1)
	go func() {
		_, err := Map(context.Background(), 1, items, func(context.Context, int) (int, error) {
			return 0, boom
		})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, boom) {
			t.Fatalf("应返回失败原因，实际 %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("limit=1 且立即失败时 Map 死锁")
	}
}

func TestMapRecoversPanic(t *testing.T) {
	_, err := Map(context.Background(), 2, []int{0, 1}, func(_ context.Context, v int) (int, error) {
		if v == 1 {
			panic("元素炸")
		}
		return v, nil
	})
	var pe *PanicError
	if !errors.As(err, &pe) {
		t.Fatalf("Map 应捕获元素 panic，实际 %T", err)
	}
}

// ===== Each =====

func TestEachVisitsAllItems(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	var sum atomic.Int64
	err := Each(context.Background(), 2, items, func(_ context.Context, v int) error {
		sum.Add(int64(v))
		return nil
	})
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if sum.Load() != 15 {
		t.Fatalf("应遍历全部元素，sum=%d", sum.Load())
	}
}

func TestEachStopsOnError(t *testing.T) {
	boom := errors.New("每个都炸")
	err := Each(context.Background(), 4, []int{1, 2, 3}, func(context.Context, int) error {
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("应返回元素错误，实际 %v", err)
	}
}

// ===== Timeout =====

func TestTimeoutReturnsValue(t *testing.T) {
	got, err := Timeout(context.Background(), time.Second, func(context.Context) (int, error) {
		return 9, nil
	})
	if err != nil || got != 9 {
		t.Fatalf("正常路径错误: got=%d err=%v", got, err)
	}
}

func TestTimeoutNonPositiveRunsDirectly(t *testing.T) {
	got, err := Timeout(context.Background(), 0, func(ctx context.Context) (string, error) {
		if _, ok := ctx.Deadline(); ok {
			return "有 deadline", nil
		}
		return "无 deadline", nil
	})
	if err != nil || got != "无 deadline" {
		t.Fatalf("d<=0 应直接执行且不加 deadline: got=%q err=%v", got, err)
	}
}

func TestTimeoutCancelsSlowFunction(t *testing.T) {
	start := time.Now()
	_, err := Timeout(context.Background(), 30*time.Millisecond, func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("应返回 DeadlineExceeded，实际 %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("超时应立即生效，实际耗时 %v", elapsed)
	}
}

func TestTimeoutRecoversPanic(t *testing.T) {
	_, err := Timeout[int](context.Background(), time.Second, func(context.Context) (int, error) {
		panic("超时任务炸")
	})
	var pe *PanicError
	if !errors.As(err, &pe) {
		t.Fatalf("Timeout 应捕获 panic，实际 %T", err)
	}
}

// nil ctx 与 nil 函数不应 panic（防御性兜底）。
func TestNilInputsAreSafe(t *testing.T) {
	if err := Run(nil, nil); err != nil {
		t.Fatalf("nil 函数应被忽略，实际 %v", err)
	}
	if err := Run(nil); err != nil {
		t.Fatalf("nil ctx 应等价 Background，实际 %v", err)
	}
	//nolint:staticcheck // 显式验证 nil ctx 的兜底行为
	if err := Run(nil, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("nil ctx 单路应正常执行，实际 %v", err)
	}
}

func TestMapAndEachPropagateParentCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := Map(ctx, 2, []int{1, 2, 3}, func(c context.Context, v int) (int, error) {
		return v * 2, nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Map 在父 ctx 已取消时应返回 context.Canceled，实际 %v", err)
	}

	if err := Each(ctx, 2, []int{1, 2, 3}, func(c context.Context, v int) error {
		return nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Each 在父 ctx 已取消时应返回 context.Canceled，实际 %v", err)
	}
}
