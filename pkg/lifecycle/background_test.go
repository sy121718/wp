package lifecycle

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestPeriodicTaskWakeTriggersRound(t *testing.T) {
	calls := make(chan struct{}, 8)
	wake := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	stop := PeriodicTask{
		Interval: time.Hour,
		Wake:     wake,
		Round:    func(context.Context) { calls <- struct{}{} },
	}.Start(ctx)
	defer func() {
		cancel()
		stop()
	}()

	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("首轮没有立即执行")
	}
	wake <- struct{}{}
	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("Wake 没有触发补跑一轮")
	}
}

func TestPeriodicTaskClosedWakeDoesNotSpin(t *testing.T) {
	var calls atomic.Int32
	wake := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	stop := PeriodicTask{
		Interval: time.Hour,
		Wake:     wake,
		Round:    func(context.Context) { calls.Add(1) },
	}.Start(ctx)
	close(wake)
	time.Sleep(50 * time.Millisecond)
	cancel()
	stop()
	if n := calls.Load(); n != 1 {
		t.Fatalf("关闭的 Wake 不应变成忙循环，实际跑了 %d 轮", n)
	}
}

func TestStartBackgroundStopsInReverseOrder(t *testing.T) {
	var order []string
	stop := StartBackground(context.Background(),
		BackgroundTask{Name: "a", Start: func(context.Context) func() {
			order = append(order, "start-a")
			return func() { order = append(order, "stop-a") }
		}},
		BackgroundTask{Name: "b", Start: func(context.Context) func() {
			order = append(order, "start-b")
			return func() { order = append(order, "stop-b") }
		}},
	)
	stop()
	stop()
	want := []string{"start-a", "start-b", "stop-b", "stop-a"}
	if len(order) != len(want) {
		t.Fatalf("启动/停止顺序 = %v，期望 %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("启动/停止顺序 = %v，期望 %v", order, want)
		}
	}
}
