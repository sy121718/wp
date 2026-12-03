package reqscope

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestOnceMemoizesPerScopeAndFallsBackWithoutScope(t *testing.T) {
	var calls atomic.Int32
	load := Once(func(_ context.Context) (int, error) {
		return int(calls.Add(1)), nil
	})

	// 未注入 scope 时每次直接调用，不 panic。
	v1, _ := load(context.Background())
	v2, _ := load(context.Background())
	if v1 != 1 || v2 != 2 {
		t.Fatalf("无 scope 应退化为直调: v1=%d v2=%d", v1, v2)
	}

	// 同一请求 scope 内并发调用只执行 1 次。
	calls.Store(0)
	ctx := With(context.Background())
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := load(ctx)
			if err != nil || got != 1 {
				t.Errorf("Once 结果异常: got=%d err=%v", got, err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("同一请求 scope 内应只调用 1 次, got=%d", calls.Load())
	}

	// 新请求 scope 独立计算。
	gotNext, _ := load(With(context.Background()))
	if gotNext != 2 {
		t.Fatalf("新 scope 应独立重新计算: got=%d want=2", gotNext)
	}
}

func TestOnceForKeysIndependentlyAndIsolatesCanceledWaiter(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32

	find := OnceFor(func(_ context.Context, id string) (string, error) {
		if id == "slow" && calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return "val:" + id, nil
	})

	base := With(context.Background())
	ctxA, cancelA := context.WithCancel(base)
	errA := make(chan error, 1)
	go func() {
		_, err := find(ctxA, "slow")
		errA <- err
	}()
	<-started

	ctxB, cancelB := context.WithCancel(base)
	errB := make(chan error, 1)
	go func() {
		_, err := find(ctxB, "slow")
		errB <- err
	}()
	cancelB()
	if err := <-errB; !errors.Is(err, context.Canceled) {
		t.Fatalf("取消的等待方应立即返回 Canceled: %v", err)
	}

	cancelA() // 首个调用方的取消也不应打断后台完成给后续调用方的结果
	close(release)
	_ = <-errA

	got, err := find(base, "slow")
	if err != nil || got != "val:slow" {
		t.Fatalf("同 scope 仍应拿到结果: got=%q err=%v", got, err)
	}
	other, _ := find(base, "fast")
	if other != "val:fast" {
		t.Fatalf("不同 key 应独立记忆化: got=%q", other)
	}
}

func TestOnceDetectsReentrantCycle(t *testing.T) {
	var self func(context.Context) (int, error)
	self = Once(func(ctx context.Context) (int, error) {
		return self(ctx)
	})

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("自重入环应触发 panic 而非永久死锁")
		}
	}()
	_, _ = self(With(context.Background()))
}
