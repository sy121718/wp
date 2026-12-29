package fxtasks

import (
	"context"
	"time"

	fxservice "go_wp/internal/module/fx/service"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

// Tasks 交出汇率每日同步后台循环。
//
// 每天凌晨（站点时区）跑一次；用 1 小时周期的 PeriodicTask 做唤醒，
// 由汇率服务内部按「是否已到当日」判重，避免重复写入。
func Tasks(runner *fxservice.Service) []lifecycle.BackgroundTask {
	if runner == nil {
		return nil
	}
	return []lifecycle.BackgroundTask{{
		Name: "fx.rate_sync",
		Start: func(ctx context.Context) func() {
			return lifecycle.PeriodicTask{
				Interval: time.Hour,
				Round: func(ctx context.Context) {
					if err := runner.SyncAllProjects(ctx, time.Now()); err != nil {
						logger.Scene("fx").Error(err, "汇率每日同步失败")
					}
				},
			}.Start(ctx)
		},
	}}
}
