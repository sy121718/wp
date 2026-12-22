package schedule_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	. "go_wp/pkg/schedule"
)

func TestFW020SlowJobDoesNotBlockFastJobAndStopTimeoutCancels(t *testing.T) {
	slowStarted := make(chan struct{}, 1)
	slowCancelled := make(chan struct{}, 1)
	var fastHits atomic.Int64

	s := mustScheduler(t, Config{PollInterval: 15 * time.Millisecond},
		Task{
			Name:               "slow",
			Expr:               "* * * * * *", // 6-field every second? No, use every second
			WithoutOverlapping: true,
			Handler: func(ctx context.Context) error {
				select {
				case slowStarted <- struct{}{}:
				default:
				}
				<-ctx.Done()
				select {
				case slowCancelled <- struct{}{}:
				default:
				}
				return ctx.Err()
			},
		},
		Task{
			Name: "fast",
			Expr: "* * * * * *",
			Handler: func(context.Context) error {
				fastHits.Add(1)
				return nil
			},
		},
	)
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Wait for slow job to start AND fast job to still run while slow is blocked
	select {
	case <-slowStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("slow job did not start in time")
	}
	deadline := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(deadline) && fastHits.Load() < 2 {
		time.Sleep(25 * time.Millisecond)
	}
	if got := fastHits.Load(); got < 2 {
		t.Fatalf("慢任务不得阻塞快任务调度，期望快任务至少运行 2 次，实际 %d", got)
	}

	// Stop with short timeout must return DeadlineExceeded and cancel in-flight slow job
	stopCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := s.Stop(stopCtx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stop 超时应返回 DeadlineExceeded，实际 %v", err)
	}
	select {
	case <-slowCancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop 超时后在途慢任务未被取消")
	}
}
