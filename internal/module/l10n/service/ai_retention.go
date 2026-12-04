package l10nservice

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/database/retention"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
)

const (
	l10nRetentionInterval = time.Hour
	l10nJobRetention      = 30 * 24 * time.Hour
	l10nRetentionBatch    = 500
)

// RetentionTasks 声明 sys_l10n_job 的保留期清理：终态行只用于排障，过期即删。
func (s *Service) RetentionTasks() []retention.Task {
	return []retention.Task{{
		Name: "sys_l10n_job", Table: "sys_l10n_job", TimeColumn: "update_time",
		Retain: l10nJobRetention, BatchSize: l10nRetentionBatch,
		Note: "AI 预译作业是运行记录：pending/running 是活动唯一键，不能删；终态行只用于排障，保留 30 天后按工程分批删除",
		Sweep: func(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
			return s.purgeFinishedJobs(ctx, cutoff, limit)
		},
	}}
}

// PurgeRetention 跑一轮保留期清理（测试与运维直接调用）。
func (s *Service) PurgeRetention(ctx context.Context) (int64, error) {
	if s == nil {
		return 0, nil
	}
	var total int64
	var errs []error
	for _, task := range s.RetentionTasks() {
		n, _, err := retention.RunTask(ctx, task, time.Now().UTC())
		if err != nil {
			errs = append(errs, err)
			continue
		}
		total += n
	}
	return total, errors.Join(errs...)
}

// purgeFinishedJobs 逐工程切 RLS 作用域删除：FORCE 策略下没有跨工程视角。
func (s *Service) purgeFinishedJobs(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	var total int64
	var errs []error
	for _, projectID := range s.knownProjects(ctx) {
		n, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (int64, error) {
			return s.jobs.PurgeFinishedTx(ctx, tx, projectID, cutoff, limit)
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		total += n
	}
	return total, errors.Join(errs...)
}

// StartL10nRetentionScheduler 启动每小时清理；测试进程直接返回空停止函数。
func StartL10nRetentionScheduler(ctx context.Context, svc *Service) func() {
	if svc == nil || utils.IsTestProcess() {
		return func() {}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	loopCtx, cancelLoop := context.WithCancel(ctx)
	wait := lifecycle.PeriodicTask{
		Interval: l10nRetentionInterval,
		Timeout:  10 * time.Minute,
		Round: func(runCtx context.Context) {
			if _, err := svc.PurgeRetention(runCtx); err != nil {
				logger.Scene("l10n").Error(err, "AI 预译作业保留期清理失败（下一轮重试）")
			}
		},
		OnPanic: func(r any) {
			logger.Scene("l10n").Error(fmt.Errorf("panic: %v", r),
				"AI 预译作业保留期清理单轮 panic（已收敛，下一轮照常）")
		},
	}.Start(loopCtx)

	var stopOnce sync.Once
	return func() {
		stopOnce.Do(func() {
			cancelLoop()
			wait()
		})
	}
}
