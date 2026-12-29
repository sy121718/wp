package lighthouse

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestAuditQueueBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newAuditQueue()
		if err := q.acquire(t.Context()); err != nil {
			t.Fatal(err)
		}
		wait := func(ctx context.Context) <-chan error {
			result := make(chan error, 1)
			go func() { result <- q.acquire(ctx) }()
			synctest.Wait()
			return result
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		first, second := wait(ctx), wait(t.Context())
		if err := q.acquire(t.Context()); !errors.Is(err, ErrBusy) {
			t.Fatalf("等待名额超限 %v", err)
		}
		cancel()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		third := wait(t.Context())
		q.release()
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		time.Sleep(31 * time.Second)
		if err := <-third; !errors.Is(err, ErrBusy) {
			t.Fatal(err)
		}
		q.release()
		if len(q.admitted) != 0 || len(q.running) != 0 {
			t.Fatal("取消或超时泄漏检测名额")
		}
	})
}
