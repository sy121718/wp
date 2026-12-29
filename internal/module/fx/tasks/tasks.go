package fxtasks

import (
	"context"
	"time"

	fxcontract "go_wp/internal/module/fx/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
)

// SyncRunner 是能跑一轮同步的服务能力（由 fx service 实现）。
type SyncRunner interface {
	// SyncAllProjects 对启用自动同步的工程各跑一轮当日同步。
	SyncAllProjects(ctx context.Context, day time.Time) error
}

// Tasks 交出汇率每日同步后台循环。
//
// 每天凌晨（站点时区）跑一次；用 1 小时周期的 PeriodicTask 做唤醒，
// 由 SyncRunner 内部按「是否已到当日」判重，避免重复写入。
func Tasks(runner SyncRunner) []lifecycle.BackgroundTask {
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

var _ = fxcontract.Service(nil)
