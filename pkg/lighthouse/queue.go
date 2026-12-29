package lighthouse

import (
	"context"
	"time"
)

// 每个进程只运行一个浏览器。预留两个等待名额，不为积压的页面再创建工作协程。
type auditQueue struct {
	admitted chan struct{}
	running  chan struct{}
}

func newAuditQueue() *auditQueue {
	return &auditQueue{admitted: make(chan struct{}, 3), running: make(chan struct{}, 1)}
}

func (q *auditQueue) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case q.admitted <- struct{}{}:
	default:
		return ErrBusy
	}
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	select {
	case q.running <- struct{}{}:
		if err := ctx.Err(); err != nil {
			q.release()
			return err
		}
		return nil
	case <-ctx.Done():
		<-q.admitted
		return ctx.Err()
	case <-timer.C:
		<-q.admitted
		return ErrBusy
	}
}

func (q *auditQueue) release() {
	<-q.running
	<-q.admitted
}
