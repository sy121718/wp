package task

import (
	"context"
	"testing"
	"time"

	"go_wp/pkg/logger"
)

// TestRunnerInheritsRequestID 证明异步任务链路保留请求 ID：
// Runner.Go 用 context.WithoutCancel 剥取消信号，但值（request_id）必须继续向下传。
func TestRunnerInheritsRequestID(t *testing.T) {
	runner := NewRunner(RunnerOptions{DefaultTimeout: 2 * time.Second})
	t.Cleanup(func() { _ = runner.Wait(context.Background()) })

	got := make(chan string, 1)
	ctx := logger.WithRequestID(context.Background(), "trace-async-1")
	runner.Go(ctx, func(taskCtx context.Context) error {
		got <- logger.RequestIDFrom(taskCtx)
		return nil
	})

	select {
	case id := <-got:
		if id != "trace-async-1" {
			t.Fatalf("异步任务丢失请求 ID：%q", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("异步任务未执行")
	}
}
