package buildservice

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"go_wp/pkg/task"
)

func TestWorkerBackoffWakeAndStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewService(nil)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		idle := defaultWorkerIdle
		for _, seconds := range []int{1, 2, 4, 5, 5} {
			start := time.Now()
			idle = s.waitForWork(ctx, idle)
			if elapsed := time.Since(start); elapsed != time.Duration(seconds)*time.Second {
				t.Fatalf("空队列等待 %s，应为 %d 秒", elapsed, seconds)
			}
		}
		tx, rollback, _ := task.EnterTxScope(ctx)
		s.wakeAfterCommit(tx)
		rollback.Discard()
		tx, commit, _ := task.EnterTxScope(ctx)
		s.wakeAfterCommit(tx)
		if len(s.wake) != 0 {
			t.Fatal("回滚或尚未提交就发出了唤醒通知")
		}
		start := time.Now()
		go func() {
			time.Sleep(time.Millisecond)
			commit.RunCommitted(nil)
		}()
		if next := s.waitForWork(ctx, idle); next != defaultWorkerIdle || time.Since(start) != time.Millisecond {
			t.Fatal("提交后应立即打断退避并恢复初始间隔")
		}
		s.wakeAfterCommit(ctx)
		s.wakeAfterCommit(ctx)
		start = time.Now()
		s.waitForWork(ctx, idle)
		if !time.Now().Equal(start) || len(s.wake) != 0 {
			t.Fatal("等待前的连续通知应合并为一次唤醒")
		}
		cancel()
		s.waitForWork(ctx, idle)
		if !time.Now().Equal(start) {
			t.Fatal("停机仍等待轮询间隔")
		}
	})
}
