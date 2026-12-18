package imbottasks

import (
	"context"
	"time"

	imbotservice "go_wp/internal/module/imbot/service"
	"go_wp/pkg/clock"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

// Tasks 返回 imbot 模块的后台常驻长连接与定时日报任务。
func Tasks(svc *imbotservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{
			Name: "imbot.runtime",
			Start: func(ctx context.Context) func() {
				runCtx, cancel := context.WithCancel(ctx)
				done := make(chan struct{})
				go func() {
					defer close(done)
					svc.RunRuntime(runCtx)
				}()
				return func() {
					cancel()
					<-done
				}
			},
		},
		{
			Name: "imbot.reports",
			Start: func(ctx context.Context) func() {
				return lifecycle.PeriodicTask{
					Interval: time.Minute,
					Timeout:  55 * time.Second,
					OnPanic: func(r any) {
						logger.Scene("imbot").With("panic", r).Warn("定时数据汇报轮次发生 panic")
					},
					Round: func(roundCtx context.Context) {
						svc.TickDueReports(roundCtx, clock.Now(roundCtx))
					},
				}.Start(ctx)
			},
		},
	}
}
