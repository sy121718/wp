package seotasks

import (
	"context"
	"time"

	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/utils"
)

const (
	syncInterval      = 24 * time.Hour
	jobResumeInterval = time.Minute
)

// Tasks 交出流量同步与任务续跑的后台循环；首轮在启动后立即执行。
func Tasks(svc *seoservice.Service) []lifecycle.BackgroundTask {
	if svc == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{
		{
			Name: "seo.async",
			Start: func(ctx context.Context) func() {
				return svc.BindLifecycle(ctx)
			},
		},
		{
			Name: "seo.sync",
			Start: func(ctx context.Context) func() {
				if utils.IsTestProcess() {
					return func() {}
				}
				return lifecycle.PeriodicTask{
					Round: func(roundCtx context.Context) {
						svc.SyncAll(roundCtx, 28)
					},
					Interval: syncInterval,
					Timeout:  15 * time.Minute,
				}.Start(ctx)
			},
		},
		{
			Name: "seo.jobs",
			Start: func(ctx context.Context) func() {
				if utils.IsTestProcess() {
					return func() {}
				}
				return lifecycle.PeriodicTask{
					Round: func(roundCtx context.Context) {
						svc.ResumeRunningJobs(roundCtx)
					},
					Interval: jobResumeInterval,
					Timeout:  5 * time.Minute,
				}.Start(ctx)
			},
		},
	}
}
